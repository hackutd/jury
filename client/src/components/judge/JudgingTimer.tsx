import { twMerge } from 'tailwind-merge';

interface JudgingTimerProps {
    time: string;
    paused: boolean;
    timeUp: boolean;
    onToggle: () => void;
}

const JudgingTimer = (props: JudgingTimerProps) => {
    return (
        <button
            type="button"
            aria-pressed={props.paused}
            aria-label={props.paused ? 'Resume timer' : 'Pause timer'}
            className={twMerge(
                'py-6 mb-4 text-6xl rounded-xl w-full border-primary border-4 border-solid text-center cursor-pointer',
                props.timeUp ? 'border-error bg-error/20' : '',
                props.paused ? 'bg-lighter/20' : ''
            )}
            onClick={props.onToggle}
        >
            {props.time}
        </button>
    );
};

export default JudgingTimer;
