import { BrowserRouter, Routes, Route } from 'react-router-dom';
import { VMProvider } from './context/VMContext';
import Layout from './components/Layout';
import Dashboard from './components/Dashboard';
import PodsPage from './components/PodsPage';
import ImagesPage from './components/ImagesPage';
import VMDetail from './components/VMDetail';

export default function App() {
  return (
    <BrowserRouter>
      <VMProvider>
        <Routes>
          <Route element={<Layout />}>
            <Route path="/" element={<Dashboard />} />
            <Route path="/pods" element={<PodsPage />} />
            <Route path="/images" element={<ImagesPage />} />
            <Route path="/vms/:namespace/:id" element={<VMDetail />} />
          </Route>
        </Routes>
      </VMProvider>
    </BrowserRouter>
  );
}
