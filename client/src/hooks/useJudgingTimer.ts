import { useCallback, useEffect, useRef, useState } from 'react';

const formatTime = (ms: number) => {
    const clamped = Math.max(0, ms);
    const minutes = Math.floor(clamped / 60000);
    const seconds = Math.floor((clamped % 60000) / 1000);
    return `${minutes < 10 ? '0' : ''}${minutes}:${seconds < 10 ? '0' : ''}${seconds}`;
};

export const useJudgingTimer = (totalSeconds: number) => {
    const [started, setStarted] = useState(false);
    const [paused, setPaused] = useState(false);
    const [timeUp, setTimeUp] = useState(false);
    const [display, setDisplay] = useState('');

    const intervalRef = useRef<number | null>(null);
    const startRef = useRef(0);
    const remainingRef = useRef(0);

    const clear = useCallback(() => {
        if (intervalRef.current !== null) {
            window.clearInterval(intervalRef.current);
            intervalRef.current = null;
        }
    }, []);

    const reset = useCallback(() => {
        clear();
        setStarted(false);
        setPaused(false);
        setTimeUp(false);
        setDisplay('');
        startRef.current = 0;
        remainingRef.current = 0;
    }, [clear]);

    const pause = useCallback(() => {
        if (!started || paused || timeUp || startRef.current === 0) return;
        clear();
        const remaining = Math.max(0, remainingRef.current - (Date.now() - startRef.current));
        remainingRef.current = remaining;
        startRef.current = 0;
        setDisplay(formatTime(remaining));
        if (remaining <= 0) {
            setTimeUp(true);
            return;
        }
        setPaused(true);
    }, [clear, paused, started, timeUp]);

    const start = useCallback(() => {
        if (totalSeconds <= 0) return;
        clear();
        const remaining = totalSeconds * 1000;
        remainingRef.current = remaining;
        startRef.current = Date.now();
        setDisplay(formatTime(remaining));
        setStarted(true);
        setPaused(false);
        setTimeUp(false);
    }, [clear, totalSeconds]);

    const resume = useCallback(() => {
        if (!started || !paused || timeUp || remainingRef.current <= 0) return;
        startRef.current = Date.now();
        setPaused(false);
    }, [paused, started, timeUp]);

    useEffect(() => {
        if (!started || paused || timeUp) return;

        const tick = () => {
            const remaining = remainingRef.current - (Date.now() - startRef.current);
            if (remaining <= 0) {
                clear();
                remainingRef.current = 0;
                startRef.current = 0;
                setDisplay('00:00');
                setTimeUp(true);
                return;
            }
            setDisplay(formatTime(remaining));
        };

        tick();
        intervalRef.current = window.setInterval(tick, 250);
        return clear;
    }, [started, paused, timeUp, clear]);

    return { started, paused, timeUp, display, start, pause, resume, reset };
};
