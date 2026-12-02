/**
 * @작성자 : jaemin.shin
 * @파일명 : main
 * @작성일 : 2026-07-03
 * @설명 : myworld 공유 캘린더 서비스 React 진입점
 */
import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App.jsx';
import './index.css';

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
);

if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/sw.js');
}
