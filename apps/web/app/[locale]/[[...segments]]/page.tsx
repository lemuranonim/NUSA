import { notFound, redirect } from "next/navigation";
import { LifeDashboard } from "../../../components/life-dashboard";
import { WorldExplorer } from "../../../components/world-explorer";
import { EconomyDashboard } from "../../../components/economy-dashboard";
import { CommunityDashboard } from "../../../components/community-dashboard";
import { GovernanceDashboard } from "../../../components/governance-dashboard";
import { AccountPanel } from "../../../components/account-panel";
import { AccountRecovery } from "../../../components/account-recovery";
import { OperationsPanel } from "../../../components/operations-panel";
import { PlayerGuide } from "../../../components/player-guide";
import { AgricultureDashboard } from "../../../components/agriculture-dashboard";
export default async function LocalePage({ params }: { params: Promise<{ locale: string; segments?: string[] }> }) {
  const { locale, segments = [] } = await params;
  if (locale !== "id" && locale !== "en") notFound();
  const path = segments.join("/");
  switch (path) {
    case "": case "dashboard": return <LifeDashboard />;
    case "character": return <LifeDashboard character />;
    case "agriculture": return <AgricultureDashboard />;
    case "world": return <WorldExplorer />;
    case "economy": return <EconomyDashboard />;
    case "market": redirect(`/${locale}/economy#market`);
    case "businesses": redirect(`/${locale}/economy#business`);
    case "community": return <CommunityDashboard />;
    case "messages": redirect(`/${locale}/community?tab=messages`);
    case "governance": return <GovernanceDashboard />;
    case "guide": return <PlayerGuide locale={locale} />;
    case "login": case "account": case "create-character": case "choose-residence": return <AccountPanel />;
    case "register": return <AccountPanel register />;
    case "account/forgot-password": return <AccountRecovery key="forgot" />;
    case "account/confirm-email": return <AccountRecovery key="confirm" confirmation />;
    case "account/recovery": return <AccountRecovery key="recovery" update />;
    case "operations": return <OperationsPanel />;
    default: notFound();
  }
}
