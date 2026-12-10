import { useEffect } from "react"
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from "react-router-dom"

import { AssistantPanel } from "@/components/assistant-panel"
import { AssistantProvider } from "@/components/assistant-provider"
import { Splash } from "@/components/splash"
import { CardScreen } from "@/screens/card"
import { DatabaseScreen } from "@/screens/database"
import { EditInstanceScreen } from "@/screens/edit"
import { HomeScreen } from "@/screens/home"
import { IndexesScreen } from "@/screens/indexes"
import { InstanceScreen } from "@/screens/instance"
import { InstanceLayout } from "@/screens/instance-layout"
import { MemoryScreen } from "@/screens/memory"
import { ChangesScreen } from "@/screens/changes"
import { MemoryDatabaseScreen } from "@/screens/memory-database"
import { BlockingScreen } from "@/screens/blocking"
import { QueryScreen } from "@/screens/query"
import { TuningScreen } from "@/screens/tuning"
import { SetupScreen } from "@/screens/setup"
import { AIScreen } from "@/screens/ai"
import { SkillsScreen } from "@/screens/skills"
import { instancePath, type FromHome } from "@/lib/paths"

export default function App() {
  // Keep one event stream open for as long as the page is shown. The exe stops a few
  // seconds after the last window drops it, so closing the window closes the app.
  useEffect(() => {
    const events = new EventSource("/api/events")
    return () => events.close()
  }, [])

  return (
    <BrowserRouter>
      <Splash />
      {/* The assistant's panel sits beside every page; the pages keep their own width beside it. */}
      <AssistantProvider>
        <div className="lg:flex">
          <div className="min-w-0 flex-1">
            <AppRoutes />
          </div>
          <AssistantPanel />
        </div>
      </AssistantProvider>
    </BrowserRouter>
  )
}

function AppRoutes() {
  return (
    <Routes>
      <Route path="/" element={<HomeScreen />} />
      <Route path="/servers/new" element={<NewServer />} />
      <Route path="/ai" element={<AIScreen />} />
      <Route path="/skills" element={<SkillsScreen />} />
      {/* Phase 5x: every page under an instance shares the layout with the navigation tree. */}
      <Route path="/instances/:id" element={<InstanceLayout />}>
        <Route index element={<InstanceScreen />} />
        <Route path="/instances/:id/edit" element={<EditInstanceScreen />} />
        <Route path="/instances/:id/memory" element={<MemoryScreen />} />
        <Route path="/instances/:id/changes" element={<ChangesScreen />} />
        <Route path="/instances/:id/memory/databases/:db" element={<MemoryDatabaseScreen />} />
        <Route path="/instances/:id/databases/:db" element={<DatabaseScreen />} />
        <Route path="/instances/:id/databases/:db/cards/:card" element={<CardScreen />} />
        <Route path="/instances/:id/databases/:db/queries/:hash" element={<QueryScreen />} />
        <Route path="/instances/:id/databases/:db/indexes" element={<IndexesScreen />} />
        <Route path="/instances/:id/databases/:db/blocking" element={<BlockingScreen />} />
        <Route path="/instances/:id/databases/:db/tuning" element={<TuningScreen />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

function NewServer() {
  const navigate = useNavigate()
  // A registration that names a database opens straight into it, as a Home tile does.
  const fromHome: FromHome = { fromHome: true }
  return (
    <SetupScreen
      onSaved={(server) => navigate(instancePath(server.id), { state: fromHome })}
      onCancel={() => navigate("/")}
    />
  )
}
