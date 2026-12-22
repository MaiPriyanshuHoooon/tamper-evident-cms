-- cms-auditor now loads revocation lists from its own folder (crl_dir), so its
-- account may add them. The table stays add-only, and only a list signed by the
-- issuer's key counts, so a list added here cannot be a false one.
GRANT INSERT ON revocation_lists TO cms_auditor;
