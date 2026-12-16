import { useCallback, useEffect, useRef, useState } from 'react';
import { Helmet } from 'react-helmet';
import { useParams } from 'react-router-dom';
import Container from '../../components/Container';
import JuryHeader from '../../components/JuryHeader';
import Paragraph from '../../components/Paragraph';
import Back from '../../components/Back';
import { getRequest, putRequest } from '../../api';
import { errorAlert, safeUrl } from '../../util';
import Star from '../../components/judge/Star';
import TextArea from '../../components/TextArea';

const Project = () => {
    const { id } = useParams();
    const [project, setProject] = useState<null | JudgedProjectWithUrl>(null);
    const [notes, setNotes] = useState('');
    const [starred, setStarred] = useState(false);
    const [saveStatus, setSaveStatus] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle');
    const lastSavedNotes = useRef('');
    const projectRef = useRef<JudgedProjectWithUrl | null>(null);
    const notesRef = useRef('');
    notesRef.current = notes;

    useEffect(() => {
        async function fetchData() {
            const projRes = await getRequest<JudgedProjectWithUrl>(`/judge/project/${id}`, 'judge');
            if (projRes.status !== 200) {
                errorAlert(projRes);
                return;
            }
            const proj = projRes.data as JudgedProjectWithUrl;
            projectRef.current = proj;
            setProject(proj);
            setNotes(proj.notes ?? '');
            lastSavedNotes.current = proj.notes ?? '';
            setStarred(proj.starred);
        }

        fetchData();
    }, [id]);

    const updateNotes = useCallback(async (notesToSave: string) => {
        const proj = projectRef.current;
        if (!proj) return false;
        if (notesToSave === lastSavedNotes.current) return true;

        setSaveStatus('saving');
        const res = await putRequest<OkResponse>(`/judge/notes/${proj.project_id}`, 'judge', {
            notes: notesToSave,
        });
        if (res.status !== 200) {
            setSaveStatus('error');
            return false;
        }

        lastSavedNotes.current = notesToSave;
        setSaveStatus('saved');
        return true;
    }, []);

    // Update notes with a delay for typing
    useEffect(() => {
        if (!project) return;
        if (notes === lastSavedNotes.current) return;

        const delayDebounceFn = setTimeout(() => {
            void updateNotes(notes);
        }, 1000);

        return () => {
            clearTimeout(delayDebounceFn);
        };
    }, [notes, project, updateNotes]);

    // Flush unsaved notes when leaving the page or hiding the tab
    useEffect(() => {
        const flush = () => {
            void updateNotes(notesRef.current);
        };

        const onVisibilityChange = () => {
            if (document.visibilityState === 'hidden') flush();
        };

        window.addEventListener('beforeunload', flush);
        document.addEventListener('visibilitychange', onVisibilityChange);
        return () => {
            window.removeEventListener('beforeunload', flush);
            document.removeEventListener('visibilitychange', onVisibilityChange);
            flush();
        };
    }, [updateNotes]);

    const updateStar = async () => {
        const res = await putRequest<OkResponse>(`/judge/star/${project?.project_id}`, 'judge', {
            starred: !starred,
        });
        if (res.status !== 200) {
            // Revert the optimistic update made by the Star component
            setStarred(starred);
            errorAlert(res);
        }
    };

    if (!project) return <div>Loading...</div>;

    return (
        <>
            <Helmet>
                <title>{`[${project.location}] ${project.name} | Judging | Jury`}</title>
            </Helmet>
            <JuryHeader withLogout />
            <Container noCenter={true} className="px-2">
                <Back location="/judge" />
                <h1 className="text-3xl mb-1 font-bold">
                    {safeUrl(project.url) ? (
                        <a
                            href={safeUrl(project.url) as string}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="hover:text-primary duration-200"
                        >
                            {project.name}
                        </a>
                    ) : (
                        <span>{project.name}</span>
                    )}
                </h1>
                <h2 className="text-xl font-bold text-light mb-2">Table {project.location}</h2>
                <div className="flex flex-row justify-center text-left mb-2 px-2">
                    <Star
                        active={starred}
                        setActive={setStarred}
                        className="mr-4"
                        onClick={updateStar}
                    />
                    <p className="text-light">
                        Star projects you think should win the top places in the hackathon.
                    </p>
                </div>
                <TextArea
                    label="Personal Notes"
                    value={notes}
                    setValue={setNotes}
                    className="mb-1"
                />
                <p className="text-xs text-lighter mb-4 min-h-[1rem]">
                    {saveStatus === 'saving' && 'Saving...'}
                    {saveStatus === 'saved' && 'Saved'}
                    {saveStatus === 'error' && 'Could not save notes'}
                </p>
                <Paragraph text={project.description} className="text-black" />
            </Container>
        </>
    );
};

export default Project;
