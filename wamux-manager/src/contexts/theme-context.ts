import { createContext } from 'react';

export type Theme = 'light' | 'dark';
export type Accent = 'green' | 'blue' | 'violet' | 'amber';
export type Density = 'comfortable' | 'compact';

export interface DarkModeContextType {
  theme: Theme;
  toggleTheme: () => void;
  accent: Accent;
  setAccent: (accent: Accent) => void;
  density: Density;
  setDensity: (density: Density) => void;
}

/** Kept outside the provider module so Fast Refresh only sees components. */
export const DarkModeContext = createContext<DarkModeContextType | undefined>(undefined);
