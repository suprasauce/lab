import { Navigate, Route, Routes } from 'react-router-dom'
import AppLayout from './components/AppLayout'
import EditorPage from './pages/EditorPage'
import BacktestsPage from './pages/BacktestsPage'
import BacktestDetailPage from './pages/BacktestDetailPage'
import StrategiesPage from './pages/StrategiesPage'
import TemplatesPage from './pages/TemplatesPage'

export default function App() {
  return (
    <Routes>
      <Route element={<AppLayout />}>
        <Route index element={<Navigate to="/conversations" replace />} />
        <Route path="editor" element={<Navigate to="/conversations" replace />} />
        <Route path="conversations" element={<EditorPage />} />
        <Route path="conversations/:cid" element={<EditorPage />} />
        <Route path="backtests" element={<BacktestsPage />} />
        <Route path="backtests/:id" element={<BacktestDetailPage />} />
        <Route path="strategies" element={<StrategiesPage />} />
        <Route path="templates" element={<TemplatesPage />} />
        <Route path="*" element={<Navigate to="/conversations" replace />} />
      </Route>
    </Routes>
  )
}
