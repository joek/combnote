import { StrictMode, useEffect } from 'react'
import { createRoot } from 'react-dom/client'
import { useTranslation } from 'react-i18next'
import { createBrowserRouter, RouterProvider, useRouteError } from 'react-router'
import { start, useSession } from './data/session'
import './i18n'
import { Admin } from './pages/Admin'
import { Apiaries, Apiary, ApiaryEdit } from './pages/Apiaries'
import { Feeding, FeedingNew } from './pages/Feedings'
import { Harvest, HarvestNew } from './pages/Harvests'
import { HiveEdit, HiveMove } from './pages/HiveForms'
import { Hive, Hives } from './pages/Hives'
import { Inspection, InspectionEdit, InspectionNew } from './pages/Inspections'
import { Members } from './pages/Members'
import { Operation } from './pages/Operation'
import { Photo } from './pages/Photos'
import { Product, Products } from './pages/Products'
import { Queen, QueenNew, Queens } from './pages/Queens'
import { Settings } from './pages/Settings'
import { EditorPages, Home, Login, TenantPages } from './pages/Start'
import { SyncPage } from './pages/Sync'
import { Scan } from './pages/Tags'
import { Task, TaskNew, Tasks } from './pages/Tasks'
import { Tokens } from './pages/Tokens'
import { TreatmentEdit, TreatmentNew, TreatmentStep } from './pages/TreatmentForms'
import { Treatment } from './pages/Treatments'
import { VarroaCount, VarroaCountEdit, VarroaCountNew } from './pages/VarroaCounts'
import { Layout } from './ui/Layout'
import { Loading, NotFound } from './ui/Page'
import './styles.css'

const router = createBrowserRouter([
  {
    element: <Layout />,
    errorElement: <Crashed />,
    children: [
      { path: '/', element: <Home /> },
      { path: '/admin', element: <Admin /> },
      { path: '/settings', element: <Settings /> },
      { path: '/sync', element: <SyncPage /> },
      {
        path: '/t/:tenantId',
        element: <TenantPages />,
        children: [
          { path: 'hives', element: <Hives /> },
          { path: 'hives/:hiveId', element: <Hive /> },
          { path: 'hives/:hiveId/inspections/:inspectionId', element: <Inspection /> },
          { path: 'varroa-counts/:countId', element: <VarroaCount /> },
          { path: 'treatments/:treatmentId', element: <Treatment /> },
          { path: 'feedings/:feedingId', element: <Feeding /> },
          { path: 'harvests/:harvestId', element: <Harvest /> },
          { path: 'tasks', element: <Tasks /> },
          { path: 'tasks/:taskId', element: <Task /> },
          { path: 'operation', element: <Operation /> },
          { path: 'tokens', element: <Tokens /> },
          { path: 'members', element: <Members /> },
          { path: 'scan', element: <Scan /> },
          { path: 'queens', element: <Queens /> },
          { path: 'queens/:queenId', element: <Queen /> },
          { path: 'products', element: <Products /> },
          { path: 'products/:productId', element: <Product /> },
          { path: 'photos/:photoId', element: <Photo /> },
          { path: 'apiaries', element: <Apiaries /> },
          { path: 'apiaries/:apiaryId', element: <Apiary /> },
          {
            element: <EditorPages />,
            children: [
              { path: 'hives/new', element: <HiveEdit /> },
              { path: 'hives/:hiveId/edit', element: <HiveEdit /> },
              { path: 'hives/:hiveId/move', element: <HiveMove /> },
              { path: 'hives/:hiveId/inspections/new', element: <InspectionNew /> },
              { path: 'hives/:hiveId/inspections/:inspectionId/edit', element: <InspectionEdit /> },
              { path: 'hives/:hiveId/varroa-counts/new', element: <VarroaCountNew /> },
              { path: 'varroa-counts/:countId/edit', element: <VarroaCountEdit /> },
              { path: 'treatments/new', element: <TreatmentNew /> },
              { path: 'treatments/:treatmentId/edit', element: <TreatmentEdit /> },
              { path: 'treatments/:treatmentId/dose', element: <TreatmentStep step="dose" /> },
              { path: 'treatments/:treatmentId/removal', element: <TreatmentStep step="removal" /> },
              { path: 'feedings/new', element: <FeedingNew /> },
              { path: 'harvests/new', element: <HarvestNew /> },
              { path: 'queens/new', element: <QueenNew /> },
              { path: 'tasks/new', element: <TaskNew /> },
              { path: 'apiaries/new', element: <ApiaryEdit /> },
              { path: 'apiaries/:apiaryId/edit', element: <ApiaryEdit /> },
            ],
          },
          { path: '*', element: <NotFound /> },
        ],
      },
      { path: '*', element: <NotFound /> },
    ],
  },
])

function App() {
  const { phase } = useSession()
  useEffect(() => {
    // Ask the browser not to remove the local data when storage runs low.
    if (phase === 'ready') void navigator.storage?.persist?.()
  }, [phase])
  if (phase === 'start') return <Loading />
  if (phase === 'ready') return <RouterProvider router={router} />
  return <Login />
}

function Crashed() {
  const { t } = useTranslation()
  console.error(useRouteError())
  return (
    <main className="center">
      <p>{t('common.crashed')}</p>
      <button className="button" onClick={() => location.reload()}>
        {t('common.reload')}
      </button>
    </main>
  )
}

start()
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
