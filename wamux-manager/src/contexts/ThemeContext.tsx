import React, { useCallback, useEffect, useRef, useState, useMemo } from 'react';

import { DarkModeContext, type Theme, type Accent, type Density } from './theme-context';

const ACCENTS: Accent[] = ['green', 'blue', 'violet', 'amber'];
const DENSITIES: Density[] = ['comfortable', 'compact'];
const THEME_TRANSITION_MS = 280;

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

  // Brief global color cross-fade while theme/accent changes; the class is
  // attached BEFORE the dataset/theme update so CSS transitions catch it.
  const transitionTimer = useRef<number | null>(null);
  const startColorTransition = useCallback(() => {
    if (typeof window === 'undefined' || typeof document === 'undefined') return;
    if (window.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches) return;
    const root = document.documentElement;
    root.classList.add('theme-transition');
    if (transitionTimer.current !== null) {
      window.clearTimeout(transitionTimer.current);
    }
    transitionTimer.current = window.setTimeout(() => {
      root.classList.remove('theme-transition');
      transitionTimer.current = null;
    }, THEME_TRANSITION_MS);
  }, []);

  useEffect(
    () => () => {
      if (transitionTimer.current !== null) {
        window.clearTimeout(transitionTimer.current);
      }
      document.documentElement.classList.remove('theme-transition');
    },
    []
  );

  // Watch for changes in system preference
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return;
    const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)');

    const handleChange = () => {
      const savedTheme = localStorage.getItem('wamux-theme') as Theme;
      if (!savedTheme) {
        startColorTransition();
        setTheme(mediaQuery.matches ? 'dark' : 'light');
      }
    };

    mediaQuery.addEventListener('change', handleChange);
    return () => mediaQuery.removeEventListener('change', handleChange);
  }, [startColorTransition]);

  const toggleTheme = () => {
    startColorTransition();
    setTheme(prevTheme => (prevTheme === 'light' ? 'dark' : 'light'));
  };

  const [accent, setAccentState] = useState<Accent>(() =>
    typeof window === 'undefined' ? 'green' : savedAccent()
  );
  const setAccent = useCallback(
    (next: Accent) => {
      startColorTransition();
      setAccentState(next);
    },
    [startColorTransition]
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
