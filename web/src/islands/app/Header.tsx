import { CogIcon } from "@app/components/icons/Icon";
import { SchemeSwitch } from "@app/components/SchemeSwitch";
import { Wordmark } from "@app/components/Wordmark";
import { AgentAccessMenu } from "@app/islands/app/AgentAccess";
import { Link } from "@app/islands/app/Link";
import { ZoneSwitch } from "@app/islands/app/ZoneSwitch";
import { useMe } from "@app/islands/app/me";
import { paths, type Route } from "@app/islands/app/route";

const link =
  "inline-flex min-h-8 items-center gap-1.5 rounded-md px-2 text-sm whitespace-nowrap text-muted hover:bg-fill hover:text-fg aria-[current=page]:bg-fill aria-[current=page]:text-fg";

/** A project's pages are under Projects, which is where they are reached from. */
const projectPages: Route["page"][] = [
  "projects",
  "dashboard",
  "live",
  "project",
];

/**
 * The bar across the top: the name, which is the projects; Users, for an admin alone; agent
 * access, the agents let in and a link for another; the color scheme; the time zone; and Settings.
 */
export function Header({ route }: { route: Route }) {
  const me = useMe();
  return (
    <header className="border-b border-line bg-bg">
      <div className="mx-auto flex w-full max-w-6xl items-center gap-2 px-(--h-padding) py-1.5">
        <Link href={paths.projects} className="mr-2 font-semibold">
          <Wordmark />
        </Link>
        <nav className="flex min-w-0 flex-1 gap-0.5">
          <Link
            href={paths.projects}
            aria-current={
              projectPages.includes(route.page) ? "page" : undefined
            }
            className={link}
          >
            Projects
          </Link>
          {me.data?.user.admin ? (
            <Link
              href={paths.users}
              aria-current={route.page === "users" ? "page" : undefined}
              className={link}
            >
              Users
            </Link>
          ) : null}
        </nav>
        <AgentAccessMenu />
        <SchemeSwitch />
        <ZoneSwitch />
        <Link
          href={paths.settings}
          aria-current={route.page === "settings" ? "page" : undefined}
          className={link}
          title="Settings"
        >
          <CogIcon />
          <span className="hidden sm:inline">Settings</span>
        </Link>
      </div>
    </header>
  );
}
