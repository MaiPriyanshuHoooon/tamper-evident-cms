// The built screens, by page id.
import { LabAlertsPage } from "./labAlerts";
import { IncomingScreen } from "./accept";
import { ActivityScreen, UsersScreen } from "./admin";
import { AnalystDashboardScreen, IoDashboardScreen, LabManagerDashboardScreen, TeamLeadDashboardScreen } from "./dashboards";
import { NewCaseScreen } from "./intake";
import { DraftScreen, MyCasesScreen } from "./mycases";
import type { PageId } from "./nav";
import { CaseItemsScreen } from "./caseItems";
import { CourtPackageScreen } from "./courtpackage";
import { ExaminationsScreen } from "./examine";
import { FiguresScreen } from "./figures";
import { ReviewScreen } from "./review";
import { RevocationListsScreen } from "./revocation";
import { TeamScreen } from "./several";
import { ProposeUser } from "./userChange";
import { ReceiveScreen, ReturnScreen } from "./signing";
import { CustodyScreen } from "./timeline";
import { CosignScreen, WaitingPanel } from "./waiting";
import { NotBuilt, type Screen } from "./pages";

const Dashboard: Screen = ({ me }) => {
  if (me.role === "io") return <IoDashboardScreen />;
  if (me.role === "lab_manager") return <LabManagerDashboardScreen />;
  if (me.role === "team_lead") return <TeamLeadDashboardScreen />;
  if (me.role === "analyst") return <AnalystDashboardScreen />;
  return <NotBuilt title="Dashboard" />;
};

export const SCREENS: Partial<Record<PageId, Screen>> = {
  dashboard: Dashboard,
  alerts: LabAlertsPage,
  assign: TeamLeadDashboardScreen,
  figures: FiguresScreen,
  incoming: ({ me, loc }) => <IncomingScreen caseRef={loc.ref} officer={me.name ?? me.user_id} />,
  users: () => <><UsersScreen /><ProposeUser /></>,
  team: ({ loc }) => <TeamScreen caseRef={loc.ref} />,
  activity: ActivityScreen,
  "revocation-lists": ({ me }) => <RevocationListsScreen role={me.role} />,
  "new-case": ({ me, loc }) => (loc.ref ? <DraftScreen key={loc.ref} me={me} id={loc.ref} /> : <NewCaseScreen key="new" me={me} />),
  "my-cases": ({ me, loc }) => <MyCasesScreen me={me} caseRef={loc.ref} />,
  "technical-review": ({ loc }) => <ReviewScreen caseRef={loc.ref} stage="technical" />,
  "final-review": ({ loc }) => <ReviewScreen caseRef={loc.ref} stage="final" />,
  "case-items": ({ loc }) => <CaseItemsScreen caseRef={loc.ref} />,
  examinations: ({ loc }) => <ExaminationsScreen caseRef={loc.ref} />,
  reports: ({ loc }) => <ExaminationsScreen caseRef={loc.ref} reports />,
  receive: ({ loc }) => <ReceiveScreen caseRef={loc.ref} />,
  return: ({ loc }) => <ReturnScreen caseRef={loc.ref} />,
  custody: ({ loc }) => <CustodyScreen caseRef={loc.ref} />,
  "court-packages": ({ loc }) => <CourtPackageScreen caseRef={loc.ref} />,
  cosign: ({ loc }) => <CosignScreen id={loc.ref} />,
  // The Auditor has no dashboard yet and confirms some user changes, so the list is on the first page.
  checks: () => <><NotBuilt title="Integrity checks" /><WaitingPanel /></>,
};
