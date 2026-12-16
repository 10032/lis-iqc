import React from 'react';
import ReactDOM from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { App } from './App';
import { ConfirmProvider } from './components/ConfirmProvider';
import { Toaster } from './components/ui/sonner';
import { I18nProvider } from './i18n';
import './index.css';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ConfirmProvider>
          <App />
          <Toaster position="top-right" closeButton />
        </ConfirmProvider>
      </QueryClientProvider>
    </I18nProvider>
  </React.StrictMode>,
);
