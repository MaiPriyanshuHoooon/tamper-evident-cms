package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/partial"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// Where the nightly jobs record how they ended: the StateDirectory of their units.
	jobRecords = "/var/lib/cms-jobs"
	// Where large files wait until they are complete, unless upload_folder names another folder: the
	// StateDirectory of cms-server.service.
	uploadFolder = "/var/lib/cms-uploads"
	// How often the unfinished uploads that are too old are removed.
	sweepEvery = time.Hour
	// How often it looks for a new backup to put into the audit log.
	backupTellEvery = time.Minute

	// The time a running request has to finish when the server is told to stop.
	stopWait = 30 * time.Second
	// The pause of the block feed after a success and after a failure.
	feedPause, feedRetry = 2 * time.Second, 5 * time.Second
	// How often it looks for a block that waits too long for its receipt.
	waitingEvery = 15 * time.Second
	// How often the clock is compared with the Auditor's, and the difference that is too large (FR-AUD-08).
	clockEvery, clockLimit = time.Minute, time.Minute
)

// serve runs the server until ctx ends.
func (s *server) serve(ctx context.Context) error {
	sender, err := feed.New(s.db, s.AuditorURL, feed.ClientTLS(s.cert, s.fingerprint), s.auditorKey, time.Now)
	if err != nil {
		return fmt.Errorf("configuration: auditor_url: %w", err)
	}
	cfg := api.Config{DB: s.db, Secrets: auth.Secrets{Key: s.totpKey}, Roots: s.roots, Origin: s.Origin, Now: time.Now,
		Files: &storage.Store{Dir: s.Storage, DB: s.db}, LockKey: s.lockKey, AuditorKey: s.auditorKey, Auditor: sender,
		DatabaseFolder: s.DatabaseFolder, JobRecords: jobRecords, Parts: &partial.Store{Dir: s.UploadFolder}}
	if err := cfg.Files.Mark(ctx); err != nil {
		return fmt.Errorf("configuration: storage: %w", err)
	}
	// Said now, not first when an officer sends a large file. Everything else works without it.
	if err := cfg.Parts.Usable(); err != nil {
		slog.Warn("cms-server: upload_folder cannot be made or written, so large files cannot be received", "folder", s.UploadFolder, "err", err)
	}
	routes := slices.Concat(api.Routes(cfg), api.SetupRoutes(cfg))
	endpoints, err := api.New(routes, auth.Sessions{DB: s.db})
	if err != nil {
		return err
	}
	// HTTP/1.1 only, so that the limits below hold for every connection.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	srv := &http.Server{
		Handler:           api.Pages(endpoints, s.web),
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{s.cert}},
		Protocols:         &protocols,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      70 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	store := &auth.RevocationLists{DB: s.db}
	s.lists.Load(ctx, store, time.Now()) // before the first sign-in can arrive
	listener, err := net.Listen("tcp", s.Listen)
	if err != nil {
		return fmt.Errorf("configuration: listen: %w", err)
	}

	background, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()
	running.Go(func() { s.lists.Keep(background, store) })
	running.Go(func() { send(background, sender) })
	running.Go(func() { watchReceipts(background, sender) })
	running.Go(func() { sendEvents(background, sender) })
	running.Go(func() { tellBackups(background, s.db) })
	running.Go(func() { watchClock(background, sender) })
	running.Go(func() { watchHeads(background, sender) })
	running.Go(func() { sweepUploads(background, cfg.Parts) })
	holds := workflow.Guard{DB: s.db, Auditor: sender, Roots: s.roots, Lists: store, Now: time.Now}
	running.Go(func() { syncHolds(background, holds) })

	served := make(chan error, 1)
	go func() { served <- srv.ServeTLS(listener, "", "") }()
	slog.Info("cms-server: listening", "address", s.Listen, "origin", s.Origin)

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	slog.Info("cms-server: stopping")
	waiting, cancel := context.WithTimeout(context.Background(), stopWait)
	defer cancel()
	err = srv.Shutdown(waiting)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("cms-server: a request did not finish in time and was cut off")
		err = srv.Close()
	}
	return err
}

// wait pauses for d and reports false if ctx ended.
func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// sweepUploads removes the unfinished uploads that are too old, until ctx ends.
func sweepUploads(ctx context.Context, parts *partial.Store) {
	for pause := time.Duration(0); wait(ctx, pause); pause = sweepEvery {
		if err := parts.Sweep(time.Now()); err != nil {
			slog.Error("cms-server: old unfinished uploads could not be removed", "err", err)
		}
	}
}

// watchReceipts raises the alert for a block that waits too long for the
// Auditor's receipt (FR-AUD-06), and for audit events that wait too long
// (FR-LOG-01), until ctx ends.
func watchReceipts(ctx context.Context, sender *feed.Sender) {
	for pause := time.Duration(0); wait(ctx, pause); pause = waitingEvery {
		blocks, err := sender.AlertWaiting(ctx)
		if len(blocks) > 0 {
			slog.Error("cms-server: alert: blocks have waited more than 5 minutes for the Auditor's receipt; tell the Lab Manager and the Auditor", "blocks", blocks)
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("cms-server: the waiting blocks could not be checked", "err", err)
		}
		overdue, err := sender.AlertQueue(ctx)
		if overdue {
			slog.Error("cms-server: alert: audit log entries have waited more than 5 minutes for the Auditor server; tell the Lab Manager and the Auditor")
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("cms-server: the waiting audit log entries could not be checked", "err", err)
		}
	}
}

// watchHeads takes the Auditor's signed statement of the heads of its audit log and alerts once an hour, until ctx
// ends (FR-AUD-13). Nothing waits for it. It logs a change of the failure, not every attempt.
func watchHeads(ctx context.Context, sender *feed.Sender) {
	failing := false
	for pause := time.Duration(0); wait(ctx, pause); pause = time.Minute {
		problem, err := sender.CheckHeads(ctx)
		if problem != "" {
			slog.Error("cms-server: alert: the Auditor server no longer holds what it stated before; tell the Lab Manager and the Auditor", "what", problem)
		}
		if ctx.Err() == nil && err != nil && !failing {
			slog.Error("cms-server: the heads of the Auditor's log cannot be taken", "err", err)
		}
		failing = err != nil
	}
}

// syncHolds hears the Auditor's holds and saves its hold blocks, until ctx ends. It logs a change of the failure,
// not every attempt; send then takes the saved blocks to the Auditor.
func syncHolds(ctx context.Context, guard workflow.Guard) {
	last := ""
	for pause := time.Duration(0); wait(ctx, pause); pause = feedRetry {
		// A change of the Auditor's key first: no answer signed with a new key is taken before it is saved.
		if changed, err := guard.SyncKey(ctx); err != nil && !errors.Is(err, feed.ErrNoAnswer) && ctx.Err() == nil {
			slog.Warn("the change of the Auditor's key was not saved", "err", err)
		} else if changed {
			slog.Info("the change of the Auditor's key was saved")
		}
		n, err := guard.SyncHolds(ctx)
		if ctx.Err() != nil {
			return
		}
		if n > 0 {
			slog.Info("cms-server: hold blocks of the Auditor saved", "blocks", n)
		}
		now := ""
		if err != nil {
			now = err.Error()
		}
		// The Auditor being away is send's to report.
		if now != last && err != nil && !errors.Is(err, feed.ErrNoAnswer) {
			slog.Error("cms-server: the holds could not be brought up to date; tell the Lab Manager and the Auditor", "err", err)
		}
		last = now
	}
}

// send feeds the Auditor until ctx ends. It logs a change, not every attempt.
func send(ctx context.Context, sender *feed.Sender) {
	const sending, unreachable, refused, held = 0, 1, 2, 3
	state := sending
	for pause := time.Duration(0); wait(ctx, pause); {
		_, err := sender.Send(ctx)
		if ctx.Err() != nil {
			return
		}
		now := sending
		pause = feedPause
		if err != nil {
			now, pause = unreachable, feedRetry
			switch {
			case errors.Is(err, feed.ErrRefused):
				now = refused
			case errors.Is(err, feed.ErrHeld):
				now = held
			}
		}
		if now == state {
			continue
		}
		state = now
		switch now {
		case sending:
			slog.Info("cms-server: Auditor reached again; the waiting blocks are sent")
		case unreachable:
			slog.Error("cms-server: Auditor cannot be reached or its answer cannot be used; blocks wait and are sent later", "err", err)
		case held:
			slog.Warn("cms-server: blocks wait without a receipt because of a hold, or of a change of the Auditor's key that waits to be signed")
		case refused:
			slog.Error("cms-server: the Auditor refuses a block; tell the Lab Manager and the Auditor", "err", err)
		}
	}
}

// sendEvents sends the audit events to the Auditor until ctx ends. It logs a change, not every attempt.
func sendEvents(ctx context.Context, sender *feed.Sender) {
	failing := false
	for pause := time.Duration(0); wait(ctx, pause); {
		_, err := sender.SendEvents(ctx)
		if ctx.Err() != nil {
			return
		}
		pause = feedPause
		if err != nil {
			pause = feedRetry
		}
		if (err != nil) == failing {
			continue
		}
		failing = err != nil
		if failing {
			slog.Error("cms-server: the audit log cannot be sent to the Auditor; it waits and is sent later", "err", err)
		} else {
			slog.Info("cms-server: the audit log is sent again")
		}
	}
}

// tellBackups puts each new backup of the database into the audit log, until ctx ends.
func tellBackups(ctx context.Context, conn *sql.DB) {
	told, failing := "", false
	for pause := time.Duration(0); wait(ctx, pause); pause = backupTellEvery {
		next, err := backup.Tell(ctx, conn, jobRecords, told)
		told = next
		if err != nil && !failing && ctx.Err() == nil {
			slog.Error("cms-server: the last backup cannot be put into the audit log; it is tried again", "err", err)
		}
		failing = err != nil
	}
}

// watchClock compares the clock with the Auditor's until ctx ends, and asks whether the Auditor still has the
// newest receipted block: after its restore from a backup it is sent what it lost. It logs a change, not every
// comparison.
func watchClock(ctx context.Context, sender *feed.Sender) {
	failing, wrong, behind := false, false, ""
	for pause := time.Duration(0); wait(ctx, pause); {
		difference, err := sender.CheckClock(ctx)
		if ctx.Err() != nil {
			return
		}
		pause = clockEvery
		if err != nil {
			pause = feedRetry
			if !failing {
				slog.Error("cms-server: the clock cannot be compared with the Auditor's", "err", err)
			}
			failing = true
			continue
		}
		if failing {
			slog.Info("cms-server: the clock is compared with the Auditor's again")
		}
		failing = false
		lacks := ""
		if err := sender.CatchUp(ctx); err != nil && ctx.Err() == nil {
			lacks = err.Error()
			if lacks != behind {
				slog.Error("cms-server: the Auditor could not be given the blocks it lacks; tell the Lab Manager and the Auditor", "err", err)
			}
		}
		behind = lacks
		if off := difference.Abs() > clockLimit; off != wrong {
			wrong = off
			if off {
				slog.Error("cms-server: alert: the clock differs from the Auditor's by more than 60 seconds; tell the Lab Manager", "difference", difference.Round(time.Second))
			} else {
				slog.Info("cms-server: the clock agrees with the Auditor's again")
			}
		}
	}
}
