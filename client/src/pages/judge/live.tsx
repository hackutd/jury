import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import Container from '../../components/Container';
import JuryHeader from '../../components/JuryHeader';
import ProjectDisplay from '../../components/judge/ProjectDisplay';
import Button from '../../components/Button';
import FinishPopup from '../../components/judge/popups/FinishPopup';
import Back from '../../components/Back';
import JudgeInfoPage from '../../components/judge/JudgeInfoPage';
import InfoPopup from '../../components/InfoPopup';
import FlagPopup from '../../components/judge/popups/FlagPopup';
import JudgingTimer from '../../components/judge/JudgingTimer';

import { getRequest, postRequest } from '../../api';
import { errorAlert } from '../../util';
import alarm from '../../assets/alarm.mp3';
import data from '../../data.json';
import TextInput from '../../components/TextInput';
import { Helmet } from 'react-helmet';
import { useGroupInfoStore } from '../../store';
import { useJudgingTimer } from '../../hooks/useJudgingTimer';

const infoPages = ['paused', 'hidden', 'no-projects', 'done', 'doneTrack'];
const infoData = [
    data.judgeInfo.paused,
    data.judgeInfo.hidden,
    data.judgeInfo.noProjects,
    data.judgeInfo.done,
    data.judgeInfo.doneTrack,
];

const audio = new Audio(alarm);
audio.loop = true;

const JudgeLive = () => {
    const navigate = useNavigate();
    const fetchGroupInfo = useGroupInfoStore((state) => state.fetchGroupInfo);
    const [verified, setVerified] = useState(false);
    const [judge, setJudge] = useState<Judge | null>(null);
    const [finishPopup, setFinishPopup] = useState<boolean>(false);
    const [flagPopup, setFlagPopup] = useState<boolean>(false);
    const [skipPopup, setSkipPopup] = useState<boolean>(false);
    const [infoPage, setInfoPage] = useState<string>('');
    const [totalJudgingTime, setTotalJudgingTime] = useState(0);
    const [audioPopupOpen, setAudioPopupOpen] = useState(false);
    const [notes, setNotes] = useState('');
    const [starred, setStarred] = useState(false);
    const [loading, setLoading] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const submittingRef = useRef(false);

    const timer = useJudgingTimer(totalJudgingTime);
    const { started, paused, timeUp, display, start, pause, resume, reset } = timer;

    useEffect(() => {
        async function fetchData() {
            // Check to see if the user is logged in
            const loggedInRes = await postRequest<OkResponse>('/judge/auth', 'judge', null);
            if (loggedInRes.data?.ok !== 1 && loggedInRes.status === 401) {
                console.error(`Judge is not logged in!`);
                navigate('/judge/login');
                return;
            }
            if (loggedInRes.status !== 200) {
                errorAlert(loggedInRes);
                return;
            }

            // Check for read welcome
            const readWelcomeRes = await getRequest<OkResponse>('/judge/welcome', 'judge');
            if (readWelcomeRes.status !== 200) {
                errorAlert(readWelcomeRes);
                return;
            }
            const readWelcome = readWelcomeRes.data?.ok === 1;
            if (!readWelcome) {
                navigate('/judge/welcome');
                return;
            }

            setVerified(true);
        }

        fetchData();
    }, []);

    // Once verification finishes, get the judge's next project to judge, as well as the timer
    async function getJudgeData() {
        setLoading(true);

        // Check to see if judging has started
        const startedRes = await getRequest<OkResponse>('/admin/started', '');
        if (startedRes.status !== 200) {
            errorAlert(startedRes);
            return;
        }
        if (startedRes.data?.ok !== 1) {
            setVerified(true);
            setInfoPage('paused');
            return;
        }

        // Check to see if deliberation has started
        const deliberationRes = await getRequest<OkResponse>('/judge/deliberation', 'judge');
        if (deliberationRes.status !== 200) {
            errorAlert(deliberationRes);
            return;
        }
        if (deliberationRes.data?.ok === 1) {
            setInfoPage('paused');
            return;
        }

        // Get judging timer
        const timerRes = await getRequest<Timer>('/admin/timer', 'judge');
        if (timerRes.status !== 200) {
            errorAlert(timerRes);
            return;
        }
        const judgingTime = timerRes.data?.judging_timer as number;
        setTotalJudgingTime(judgingTime);

        // Get the judge
        const judgeRes = await getRequest<Judge>('/judge', 'judge');
        if (judgeRes.status !== 200) {
            errorAlert(judgeRes);
            return;
        }
        const theJudge = judgeRes.data as Judge;

        // If the judge is disabled, redirect to the disabled page
        if (!theJudge.active) {
            setInfoPage('hidden');
            return;
        }

        // Fetch group info
        await fetchGroupInfo();

        // If the judge has a current project, use that
        if (theJudge.current) {
            setJudge(theJudge);
            setLoading(false);
            return;
        }

        // Otherwise, query for the next project to judge
        const newProject = await postRequest<NextJudgeProject>('/judge/next', 'judge', null);
        if (newProject.status !== 200) {
            errorAlert(newProject);
            return;
        }

        // No project has been returned (all projects have been judged)
        if (!newProject.data?.project_id) {
            setInfoPage(theJudge.track === '' ? 'done' : 'doneTrack');
            return;
        }

        // Set the judge's current project
        theJudge.current = newProject.data.project_id;
        setJudge(theJudge);
        setLoading(false);
    }

    // Get judge data after verification
    useEffect(() => {
        if (!verified) return;
        if (infoPage === 'paused') return;

        getJudgeData();
    }, [verified]);

    // When time is up, show popup and play sound
    useEffect(() => {
        if (!timeUp) return;

        setAudioPopupOpen(true);
        audio.currentTime = 0;
        void audio.play().catch(() => {});
    }, [timeUp]);

    // Stop audio when the popup is closed
    useEffect(() => {
        if (audioPopupOpen) return;
        audio.pause();
        audio.currentTime = 0;
    }, [audioPopupOpen]);

    // Stop audio if the page unmounts while the alarm is playing
    useEffect(() => {
        return () => {
            audio.pause();
            audio.currentTime = 0;
        };
    }, []);

    const actionCallback = async () => {
        setJudge(null);
        setNotes('');
        setStarred(false);
        reset();
        await getJudgeData();
    };

    const finishJudging = async () => {
        if (submittingRef.current) return;
        submittingRef.current = true;
        setSubmitting(true);
        const res = await postRequest<OkResponse>('/judge/finish', 'judge', {
            notes,
            starred,
        });
        if (res.status !== 200) {
            errorAlert(res);
            submittingRef.current = false;
            setSubmitting(false);
            return;
        }

        setFinishPopup(false);
        submittingRef.current = false;
        setSubmitting(false);
        navigate('/judge');
    };

    // Display an error page if an error condition holds
    const infoIndex = infoPages.indexOf(infoPage);
    if (infoIndex !== -1) {
        return (
            <JudgeInfoPage
                title={infoData[infoIndex].title}
                description={infoData[infoIndex].description}
            />
        );
    }

    // Show loading screen if judge does not exist
    if (!judge) {
        return (
            <>
                <JuryHeader withLogout />
                <Container className="px-2">
                    <h1>Loading...</h1>
                </Container>
            </>
        );
    }

    // Open popup when clicked
    const openPopup = (pop: JudgePopupState) => {
        // Pause the timer before opening popup
        pause();

        // Open specified popup
        switch (pop) {
            case 'vote':
                setFinishPopup(true);
                break;
            case 'flag':
                setFlagPopup(true);
                break;
            case 'skip':
                setSkipPopup(true);
                break;
            default:
                alert('Invalid popup state!');
                break;
        }
    };

    const closePopup = (setOpen: React.Dispatch<React.SetStateAction<boolean>>) => {
        setOpen(false);
        if (started && paused) {
            resume();
        }
    };

    const canFinish = totalJudgingTime === 0 || started;

    return (
        <>
            <Helmet>
                <title>Live Judging | Jury</title>
            </Helmet>
            <JuryHeader withLogout />
            <Container noCenter className="px-2 pb-4">
                <Back location="/judge" />
                <div className="p-2 pb-4">
                    {totalJudgingTime === 0 ? null : !started ? (
                        <Button
                            type="primary"
                            className="py-8 text-4xl md:text-5xl rounded-xl mb-4"
                            full
                            disabled={loading || submitting}
                            onClick={start}
                        >
                            Start Judging
                        </Button>
                    ) : (
                        <JudgingTimer
                            time={display}
                            paused={paused}
                            timeUp={timeUp}
                            onToggle={() => {
                                if (paused) {
                                    resume();
                                    return;
                                }
                                pause();
                            }}
                        />
                    )}
                    <div className="flex items-center">
                        <Button
                            type="error"
                            className="mr-2 py-1 text-xl basis-2/5"
                            disabled={loading || submitting}
                            onClick={() => {
                                openPopup('flag');
                            }}
                        >
                            Flag
                        </Button>
                        <Button
                            type="primary"
                            className="bg-gold mx-2 py-1 text-xl basis-2/5 text-black disabled:bg-backgroundDark disabled:text-lighter hover:bg-goldDark hover:text-black"
                            disabled={judge === null || loading || submitting}
                            onClick={() => {
                                openPopup('skip');
                            }}
                        >
                            Skip
                        </Button>
                        <Button
                            type="primary"
                            className="ml-2 py-1 text-xl"
                            disabled={judge === null || !canFinish || loading || submitting}
                            onClick={() => {
                                openPopup('vote');
                            }}
                        >
                            Done
                        </Button>
                    </div>
                </div>
                {judge.current && <ProjectDisplay judge={judge} projectId={judge.current} />}
                {/* Dummy div for fixed text input */}
                <div className="w-full py-2 h-16"></div>
                <div className="fixed bottom-0 flex justify-center p-2 pt-1 w-full left-0 bg-background border-t-2 border-lightest">
                    <TextInput
                        label="Personal notes"
                        placeholder="Write your notes here..."
                        text={notes}
                        setText={setNotes}
                        className="w-full md:w-[30rem]"
                    />
                </div>
                <FinishPopup
                    enabled={finishPopup}
                    setEnabled={(v) => (v ? setFinishPopup(true) : closePopup(setFinishPopup))}
                    judge={judge}
                    callback={finishJudging}
                    notes={notes}
                    setNotes={setNotes}
                    starred={starred}
                    setStarred={setStarred}
                    submitting={submitting}
                />
                <FlagPopup
                    enabled={flagPopup}
                    setEnabled={(v) => (v ? setFlagPopup(true) : closePopup(setFlagPopup))}
                    onSubmit={actionCallback}
                />
                <FlagPopup
                    enabled={skipPopup}
                    setEnabled={(v) => (v ? setSkipPopup(true) : closePopup(setSkipPopup))}
                    onSubmit={actionCallback}
                    isSkip
                />
                <InfoPopup
                    enabled={audioPopupOpen}
                    setEnabled={setAudioPopupOpen}
                    title="Time is Up!"
                    submitText="Close"
                >
                    Please remind the participant that they should be done with their presentation.
                </InfoPopup>
            </Container>
        </>
    );
};

export default JudgeLive;
