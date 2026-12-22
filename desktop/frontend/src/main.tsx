import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/inter';
import '@fontsource-variable/jetbrains-mono';
import './styles/index.css';
import App from './App';

const container = document.getElementById('root');
if (!container) throw new Error('找不到应用挂载点 #root');

createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
