import React, { useEffect, useState, useMemo } from 'react';

import { DarkModeContext, type Theme, type Accent, type Density } from './theme-context';

const ACCENTS: Accent[] = ['green', 'blue', 'violet', 'amber'];
const DENSITIES: Density[] = ['comfortable', 'compact'];

function savedAccent(): Accent {
  const saved = localStorage.getItem('wamux-accent') as Accent;
  return ACCENTS.includes(saved) ? saved : 'green';
}

function savedDensity(): Density {
  const saved = localStorage.getItem('wamux-density') as Density;
  return DENSITIES.includes(saved) ? saved : 'comfortable';
}

// Provider that will be used at the root of the application
export function DarkModeProvider({ children }: { children: React.ReactNode }) {
  const [theme, setTheme] = useState<Theme>(() => {
    // If we're on the server, return 'light' as default
    if (typeof window === 'undefined') return 'light';

    // Check localStorage
    const savedTheme = localStorage.getItem('wamux-theme') as Theme;
    if (savedTheme) return savedTheme;

    // Check system preference
    if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      return 'dark';
    }

    return 'light';
  });

  // Apply theme to document
  useEffect(() => {
    const root = window.document.documentElement;

    if (theme === 'dark') {
      root.classList.add('dark');
    } else {
      root.classList.remove('dark');
    }

    // Save to localStorage
    localStorage.setItem('wamux-theme', theme);
  }, [theme]);

  // Watch for changes in system preference
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return;
    const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)');

    const handleChange = () => {
      const savedTheme = localStorage.getItem('wamux-theme') as Theme;
      if (!savedTheme) {
        setTheme(mediaQuery.matches ? 'dark' : 'light');
      }
    };

    mediaQuery.addEventListener('change', handleChange);
    return () => mediaQuery.removeEventListener('change', handleChange);
  }, []);

  const toggleTheme = () => {
    setTheme(prevTheme => (prevTheme === 'light' ? 'dark' : 'light'));
  };

  const [accent, setAccent] = useState<Accent>(() =>
    typeof window === 'undefined' ? 'green' : savedAccent()
  );
  const [density, setDensity] = useState<Density>(() =>
    typeof window === 'undefined' ? 'comfortable' : savedDensity()
  );

  useEffect(() => {
    const root = window.document.documentElement;
    root.dataset.accent = accent;
    localStorage.setItem('wamux-accent', accent);
  }, [accent]);

  useEffect(() => {
    const root = window.document.documentElement;
    root.dataset.density = density;
    localStorage.setItem('wamux-density', density);
  }, [density]);

  // Memoize context value to avoid unnecessary re-renders
  const contextValue = useMemo(
    () => ({ theme, toggleTheme, accent, setAccent, density, setDensity }),
    [theme, accent, density]
  );

  return <DarkModeContext.Provider value={contextValue}>{children}</DarkModeContext.Provider>;
}
