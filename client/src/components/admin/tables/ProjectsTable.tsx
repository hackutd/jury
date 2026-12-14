import { useEffect, useState } from 'react';
import ProjectRow from './ProjectRow';
import { useAdminStore, useAdminTableStore, useFlagsStore, useOptionsStore } from '../../../store';
import HeaderEntry from './HeaderEntry';
import { ProjectSortField } from '../../../enums';
import AdminTable from './AdminTable';

const ProjectsTable = () => {
    const unsortedProjects = useAdminStore((state) => state.projects);
    const fetchProjects = useAdminStore((state) => state.fetchProjects);
    const flags = useFlagsStore((state) => state.flags);
    const [sortState, setSortState] = useState<SortState<ProjectSortField>>({
        field: ProjectSortField.None,
        ascending: true,
    });
    const options = useOptionsStore((state) => state.options);
    const selectedTrack = useOptionsStore((state) => state.selectedTrack);
    const setSelected = useAdminTableStore((state) => state.setSelected);
    const projects = useAdminTableStore((state) => state.projects);
    const setProjects = useAdminTableStore((state) => state.setProjects);

    const updateSort = (field: SortField) => {
        if (sortState.field === field) {
            // If sorted on same field and descending, reset sort state
            if (!sortState.ascending) {
                setSortState({
                    field: ProjectSortField.None,
                    ascending: true,
                });
                return;
            }

            // Otherwise, sort descending
            setSortState({
                field,
                ascending: false,
            });
        } else {
            // If in different sorted state, sort ascending on new field
            setSortState({
                field: field as ProjectSortField,
                ascending: true,
            });
        }
    };

    // On load, fetch projects
    useEffect(() => {
        fetchProjects();
    }, [fetchProjects]);

    // When projects, flags, sort, or track changes, re-sort and keep selections in sync.
    useEffect(() => {
        // Filter by track if enabled
        const filteredProjects =
            options.judge_tracks && selectedTrack !== ''
                ? unsortedProjects.filter(
                      (project) => project.challenge_list.indexOf(selectedTrack) !== -1
                  )
                : unsortedProjects;

        // eslint-disable-next-line @typescript-eslint/no-unused-vars
        let sortFunc = (_: Project, __: Project) => 0;
        const asc = sortState.ascending ? 1 : -1;
        switch (sortState.field) {
            case ProjectSortField.Name:
                sortFunc = (a, b) => a.name.localeCompare(b.name) * asc;
                break;
            case ProjectSortField.Flagged:
                sortFunc = (a, b) => {
                    const flagsA = flags.filter(
                        (flag) => !flag.reason.includes('busy') && flag.project_id === a.id
                    ).length;
                    const flagsB = flags.filter(
                        (flag) => !flag.reason.includes('busy') && flag.project_id === b.id
                    ).length;
                    return (flagsB - flagsA) * asc;
                };
                break;
            case ProjectSortField.TableNumber:
                sortFunc = (a, b) => (a.location - b.location) * asc;
                break;
            case ProjectSortField.Group:
                sortFunc = (a, b) => (a.group - b.group) * asc;
                break;
            case ProjectSortField.Score:
                sortFunc = (a, b) => (a.score - b.score) * asc;
                break;
            case ProjectSortField.Stars:
                sortFunc = (a, b) => {
                    if (options.judge_tracks && selectedTrack !== '') {
                        const ats = a.track_stars[selectedTrack] ?? 0;
                        const bts = b.track_stars[selectedTrack] ?? 0;
                        return (ats - bts) * asc;
                    }
                    return (a.stars - b.stars) * asc;
                };
                break;
            case ProjectSortField.Seen:
                sortFunc = (a, b) => {
                    if (options.judge_tracks && selectedTrack !== '') {
                        const ats = a.track_seen[selectedTrack] ?? 0;
                        const bts = b.track_seen[selectedTrack] ?? 0;
                        return (ats - bts) * asc;
                    }
                    return (a.seen - b.seen) * asc;
                };
                break;
            case ProjectSortField.Updated:
                sortFunc = (a, b) => (a.last_activity - b.last_activity) * asc;
                break;
        }

        const sortedProjects = sortState.field === ProjectSortField.None
            ? filteredProjects
            : [...filteredProjects].sort(sortFunc);

        const { projects: previousProjects, selected: previousSelected } =
            useAdminTableStore.getState();
        const selectedById = new Map(
            previousProjects.map((project, index) => [project.id, previousSelected[index] ?? false])
        );
        setProjects(sortedProjects);
        setSelected(sortedProjects.map((project) => selectedById.get(project.id) ?? false));
    }, [unsortedProjects, flags, sortState, selectedTrack, options.judge_tracks]);

    return (
        <AdminTable>
            <tr>
                <th className="w-12"></th>
                <HeaderEntry
                    name="Name"
                    updateSort={updateSort}
                    sortField={ProjectSortField.Name}
                    sortState={sortState}
                    align="left"
                />
                <HeaderEntry
                    name="Flagged"
                    updateSort={updateSort}
                    sortField={ProjectSortField.Flagged}
                    sortState={sortState}
                />
                <HeaderEntry
                    name="Table #"
                    updateSort={updateSort}
                    sortField={ProjectSortField.TableNumber}
                    sortState={sortState}
                />
                {options.multi_group && selectedTrack === '' && (
                    <HeaderEntry
                        name="Group"
                        updateSort={updateSort}
                        sortField={ProjectSortField.Group}
                        sortState={sortState}
                    />
                )}
                {selectedTrack === '' && (
                    <HeaderEntry
                        name="Score"
                        updateSort={updateSort}
                        sortField={ProjectSortField.Score}
                        sortState={sortState}
                    />
                )}
                <HeaderEntry
                    name="Stars"
                    updateSort={updateSort}
                    sortField={ProjectSortField.Stars}
                    sortState={sortState}
                />
                <HeaderEntry
                    name="Seen"
                    updateSort={updateSort}
                    sortField={ProjectSortField.Seen}
                    sortState={sortState}
                />
                <HeaderEntry
                    name="Updated"
                    updateSort={updateSort}
                    sortField={ProjectSortField.Updated}
                    sortState={sortState}
                />
                <th className="text-right w-24">Actions</th>
            </tr>
            {projects.map((project: Project, idx) => (
                <ProjectRow key={idx} idx={idx} project={project} />
            ))}
        </AdminTable>
    );
};

export default ProjectsTable;
