// The built screens, by page id.
import { t } from "./text";
import { ActingScreen } from "./acting";
import { dashboardPath } from "./api";
import { LabAlertsPage } from "./labAlerts";
import { IncomingScreen } from "./accept";
import { ActivityScreen, UsersScreen } from "./admin";
import { AnalystDashboardScreen, AnalystItemsScreen, AssignScreen, CollectScreen, IoDashboardScreen, PriorityQueueScreen, LabManagerDashboardScreen, TeamLeadDashboardScreen } from "./dashboards";
import { NewCaseScreen } from "./intake";
import { DraftScreen, MyCasesScreen } from "./mycases";
import type { PageId } from "./nav";
import { ReceiptScreen } from "./receipt";
import { CaseItemsScreen } from "./caseItems";
import { CourtPackageScreen } from "./courtpackage";
import { ExaminationsScreen } from "./examine";
import { FiguresScreen } from "./figures";
import { HelpPage } from "./help";
import { ReviewScreen } from "./review";
import { InTheProgram } from "./palette";
import { SearchView } from "./search";
import { RevocationListsScreen } from "./revocation";
import { TeamScreen } from "./several";
import { SettingsPage } from "./settings";
import { BackupsScreen, HealthScreen, RolesScreen } from "./system";
import { ResetForm } from "./userChange";
import { ReceiveScreen, ReturnScreen } from "./signing";
import { CustodyScreen } from "./timeline";
import { PageHead } from "./ui";
import { CosignScreen, userChangesOnly, WaitingPanel } from "./waiting";
import { NotBuilt, type Screen } from "./pages";

const Dashboard: Screen = ({ me }) => {
  if (me.role === "io") return <IoDashboardScreen />;
  if (me.role === "lab_manager") return <LabManagerDashboardScreen />;
  if (me.role === "team_lead") return <TeamLeadDashboardScreen />;
  if (me.role === "analyst") return <AnalystDashboardScreen />;
  return <NotBuilt title={t("Dashboard")} />;
};

export const SCREENS: Partial<Record<PageId, Screen>> = {
  help: HelpPage,
  dashboard: Dashboard,
  alerts: LabAlertsPage,
  search: ({ me }) => <SearchView others={(words) => <InTheProgram me={me} words={words} />} />,
  collect: CollectScreen,
  priority: ({ me }) => <PriorityQueueScreen path={dashboardPath(me, "lab_manager")} />,
  "analyst-items": AnalystItemsScreen,
  figures: FiguresScreen,
  assign: ({ me }) => <AssignScreen path={dashboardPath(me, "team_lead")} />,
  incoming: ({ me, loc }) => <IncomingScreen caseRef={loc.ref} officer={me.name ?? me.user_id} path={dashboardPath(me, "lab_manager")} />,
  acting: ({ me }) => <ActingScreen role={me.role} />,
  users: UsersScreen,
  settings: SettingsPage,
  team: ({ me, loc }) => <TeamScreen caseRef={loc.ref} path={dashboardPath(me, "team_lead")} />,
  activity: ActivityScreen,
  roles: RolesScreen,
  health: HealthScreen,
  backups: BackupsScreen,
  "revocation-lists": ({ me }) => <RevocationListsScreen role={me.role} />,
  "new-case": ({ me, loc }) => (loc.ref ? <DraftScreen key={loc.ref} me={me} id={loc.ref} /> : <NewCaseScreen key="new" me={me} />),
  "my-cases": ({ me, loc }) => <MyCasesScreen me={me} caseRef={loc.ref} />,
  "technical-review": ({ me, loc }) => <ReviewScreen caseRef={loc.ref} stage="technical" path={dashboardPath(me, "team_lead")} />,
  "final-review": ({ me, loc }) => <ReviewScreen caseRef={loc.ref} stage="final" path={dashboardPath(me, "lab_manager")} />,
  "case-items": ({ me, loc }) => <CaseItemsScreen caseRef={loc.ref} path={dashboardPath(me, "lab_manager")} />,
  examinations: ({ loc }) => <ExaminationsScreen caseRef={loc.ref} />,
  reports: ({ loc }) => <ExaminationsScreen caseRef={loc.ref} reports />,
  receive: ({ loc }) => <ReceiveScreen caseRef={loc.ref} />,
  return: ({ loc }) => <ReturnScreen caseRef={loc.ref} />,
  custody: ({ loc }) => <CustodyScreen caseRef={loc.ref} />,
  receipt: ({ loc }) => <ReceiptScreen caseRef={loc.ref} />,
  "court-packages": ({ loc }) => <CourtPackageScreen caseRef={loc.ref} />,
  cosign: ({ loc }) => <CosignScreen id={loc.ref} />,
  "user-changes": () => <><PageHead title={t("User changes")} /><WaitingPanel only={userChangesOnly} /><ResetForm /></>,
  // The Auditor has no dashboard yet and confirms some user changes, so the list is on the first page.
  checks: () => <><NotBuilt title={t("Integrity checks")} /><WaitingPanel /></>,
};
