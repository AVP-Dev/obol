import { useEffect, useState } from 'react';

/**
 * Delays showing loading placeholders so fast local/LAN fetches complete
 * without flashing a transient "Loading..." frame on initial page visit.
 */
export function useDelayedLoading(loading: boolean, delayMs = 150): boolean {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!loading) {
      setVisible(false);
      return;
    }
    const timer = window.setTimeout(() => setVisible(true), delayMs);
    return () => window.clearTimeout(timer);
  }, [loading, delayMs]);

  return visible;
}
