import { useEffect, useState } from 'react';
import { Helmet } from 'react-helmet';
import { twMerge } from 'tailwind-merge';
import Paragraph from '../Paragraph';
import { getRequest } from '../../api';
import { errorAlert, safeUrl } from '../../util';
import { useGroupInfoStore } from '../../store';

interface ProjectDisplayProps {
    /* Project ID to display */
    projectId: string;

    /* Judge for the project */
    judge: Judge;

    /* Define the className */
    className?: string;
}

const ProjectDisplay = (props: ProjectDisplayProps) => {
    const [project, setProject] = useState<Project | null>(null);
    const groupsEnabled = useGroupInfoStore((state) => state.enabled);
    const groupNames = useGroupInfoStore((state) => state.names);

    useEffect(() => {
        async function fetchData() {
            if (!props.projectId) return;

            const projRes = await getRequest<Project>(`/project/${props.projectId}`, 'judge');
            if (projRes.status !== 200) {
                errorAlert(projRes);
                return;
            }

            const newProject = projRes.data as Project;
            setProject(newProject);
        }

        fetchData();
    }, [props.projectId]);

    if (!project) {
        return <div className={twMerge('px-2', props.className)}>Loading...</div>;
    }

    return (
        <div className={twMerge('px-2', props.className)}>
            <Helmet>
                <title>{`[${project.location}] ${project.name} | Judging | Jury`}</title>
            </Helmet>
            <h1 className="text-3xl mb-0 font-bold">
                {safeUrl(project.url) ? (
                    <a href={safeUrl(project.url) as string} target="_blank" rel="noopener noreferrer">
                        {project.name}
                    </a>
                ) : (
                    <span>{project.name}</span>
                )}
            </h1>
            <h2 className="text-xl mb-2">
                Table {project.location}
                {groupsEnabled && (
                    <span className="ml-4 text-lighter">[{groupNames[project.group]}]</span>
                )}
            </h2>
            <Paragraph className="text-light" text={project.description} />
        </div>
    );
};

export default ProjectDisplay;
