import { useEffect } from "react";

import { Boundary } from "@app/components/Boundary";
import { Dashboard } from "@app/islands/app/Dashboard";
import { Header } from "@app/islands/app/Header";
import { Link } from "@app/islands/app/Link";
import { LivePage } from "@app/islands/app/Live";
import { useMe } from "@app/islands/app/me";
import { useProject } from "@app/islands/app/ProjectNav";
import { ProjectSettings } from "@app/islands/app/ProjectSettings";
import { Projects } from "@app/islands/app/Projects";
import { paths, useRoute, type Route } from "@app/islands/app/route";
import { Settings } from "@app/islands/app/Settings";
import { Users } from "@app/islands/app/Users";
import { setZone } from "@app/zone";

export function App() {
  const route = useRoute();
  // The zone the user keeps, over what this browser remembered of it.
  const saved = useMe().data?.user.zone;
  useEffect(() => {
    if (saved) setZone(saved);
  }, [saved]);
  return (
    <div className="flex min-h-dvh flex-col">
      {"project" in route ? (
        <ProjectTitle id={route.project} page={route.page} />
      ) : (
        <Title parts={[pageNames[route.page]]} />
      )}
      <Header route={route} />
      <Boundary what="This page" key={route.page}>
        <Page route={route} />
      </Boundary>
    </div>
  );
}

// What a tab is called, after what is in it: "Live · Harbor Tapes · statio", so a row of tabs
// tells projects apart by the start of each.
const pageNames: Record<Route["page"], string> = {
  projects: "Projects",
  dashboard: "",
  live: "Live",
  project: "Settings",
  settings: "Settings",
  users: "Users",
  missing: "Not found",
};

function Title({ parts }: { parts: string[] }) {
  const title = [...parts.filter(Boolean), "statio"].join(" · ");
  useEffect(() => {
    document.title = title;
  }, [title]);
  return null;
}

function ProjectTitle({ id, page }: { id: string; page: Route["page"] }) {
  const project = useProject(id);
  return <Title parts={[pageNames[page], project.data?.project.name ?? ""]} />;
}

function Page({ route }: { route: Route }) {
  switch (route.page) {
    case "projects":
      return <Projects />;
    case "dashboard":
      return (
        <Dashboard
          key={route.project}
          project={route.project}
          view={route.view}
        />
      );
    case "live":
      return (
        <LivePage
          key={route.project}
          project={route.project}
          view={route.view}
        />
      );
    case "project":
      return <ProjectSettings key={route.project} project={route.project} />;
    case "settings":
      return <Settings />;
    case "users":
      return <Users />;
    case "missing":
      return (
        <main className="flex flex-1 flex-col items-center justify-center gap-3 p-4">
          <p className="text-sm text-muted">Page not found.</p>
          <Link href={paths.projects} className="text-sm underline">
            Back to projects
          </Link>
        </main>
      );
  }
}
