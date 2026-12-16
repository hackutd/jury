import {
    DndContext,
    DragEndEvent,
    DragOverEvent,
    DragOverlay,
    DragStartEvent,
    KeyboardSensor,
    UniqueIdentifier,
    closestCenter,
    useSensor,
    useSensors,
} from '@dnd-kit/core';
import Droppable from './Droppable';
import RankItem from './RankItem';
import CustomPointerSensor from './CustomPointerSensor';
import { arrayMove, sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import { useEffect, useRef, useState } from 'react';
import { postRequest } from '../../../api';
import { errorAlert } from '../../../util';

interface RankingProps {
    judge: Judge | null;
    deliberation: boolean;
}

const Ranking = ({ judge, deliberation }: RankingProps) => {
    const [activeId, setActiveId] = useState<number | null>(null);
    const [activeDropzone, setActiveDropzone] = useState<string | null>(null);
    const [disabled, setDisabled] = useState(false);
    const sensors = useSensors(
        useSensor(CustomPointerSensor, {
            activationConstraint: {
                distance: 5,
            },
        }),
        useSensor(KeyboardSensor, {
            coordinateGetter: sortableKeyboardCoordinates,
        })
    );
    const [ranked, setRanked] = useState<SortableJudgedProject[]>([]);
    const [unranked, setUnranked] = useState<SortableJudgedProject[]>([]);
    const [loaded, setLoaded] = useState(false);
    const rankedRef = useRef<SortableJudgedProject[]>([]);
    const unrankedRef = useRef<SortableJudgedProject[]>([]);
    const lastSavedRanking = useRef<string[]>([]);
    const saveSeq = useRef(0);

    useEffect(() => {
        rankedRef.current = ranked;
    }, [ranked]);
    useEffect(() => {
        unrankedRef.current = unranked;
    }, [unranked]);

    // Load all projects when judge loads
    useEffect(() => {
        async function fetchData() {
            if (!judge) return;

            const allProjects = judge.seen_projects.map((p, i) => ({
                id: i + 1,
                ...p,
            }));

            const rankedProjects = judge.rankings.map((r) =>
                allProjects.find((p) => p.project_id === r)
            ) as SortableJudgedProject[];
            const unrankedProjects = allProjects.filter((p) =>
                judge.rankings.every((r) => r !== p.project_id)
            );
            unrankedProjects.reverse();

            setRanked(rankedProjects);
            setUnranked(unrankedProjects);
            rankedRef.current = rankedProjects;
            unrankedRef.current = unrankedProjects;
            lastSavedRanking.current = rankedProjects.map((p) => p.project_id);
            setLoaded(true);
        }

        fetchData();
    }, [judge]);

    const handleDragStart = (event: DragStartEvent) => {
        const { active } = event;
        setActiveId(active.id as number);
    };

    const handleDragOver = (event: DragOverEvent) => {
        const { active, over } = event;
        const { id } = active;

        // Keep overlay/active item visible while dragging over empty space.
        if (over === null) {
            return;
        }
        const { id: overId } = over;

        const activeRanked = isRankedObject(id);
        const overRanked = isRankedObject(overId);

        setActiveDropzone(overRanked ? 'ranked' : 'unranked');

        // If moving to new container, swap the item to the new list
        if (activeRanked !== overRanked) {
            const activeContainer = activeRanked ? rankedRef.current : unrankedRef.current;
            const overContainer = overRanked ? rankedRef.current : unrankedRef.current;
            const oldIndex = activeContainer.findIndex((i) => i.id === active.id);
            const newIndex = overContainer.findIndex((i) => i.id === over.id);
            if (oldIndex === -1) return;
            const proj = activeContainer[oldIndex];
            const newActive = [
                ...activeContainer.slice(0, oldIndex),
                ...activeContainer.slice(oldIndex + 1),
            ];
            const insertAt = newIndex === -1 ? newOverLength(overContainer) : newIndex;
            const newOver = [
                ...overContainer.slice(0, insertAt),
                proj,
                ...overContainer.slice(insertAt),
            ];
            if (activeRanked) {
                setRanked(newActive);
                setUnranked(newOver);
                rankedRef.current = newActive;
                unrankedRef.current = newOver;
            } else {
                setRanked(newOver);
                setUnranked(newActive);
                rankedRef.current = newOver;
                unrankedRef.current = newActive;
            }
        }
    };

    const newOverLength = (arr: SortableJudgedProject[]) => arr.length;

    const handleDragEnd = (event: DragEndEvent) => {
        const { active, over } = event;
        const { id } = active;

        // Always clear drag UI state, even when dropped outside a container.
        setActiveDropzone(null);
        setActiveId(null);
        setDisabled(false);
        if (over === null) {
            // Persist any cross-container move that already happened during drag-over.
            void saveSort(rankedRef.current);
            return;
        }
        const { id: overId } = over;

        const activeRanked = isRankedObject(id);
        const overRanked = isRankedObject(overId);

        if (activeRanked === overRanked) {
            const currProjs = activeRanked ? rankedRef.current : unrankedRef.current;
            const oldIndex = currProjs.findIndex((i) => i.id === active.id);
            const newIndex = currProjs.findIndex((i) => i.id === over.id);
            if (oldIndex === -1 || newIndex === -1 || oldIndex === newIndex) {
                if (activeRanked) void saveSort(rankedRef.current);
                return;
            }
            const newProjects: SortableJudgedProject[] = arrayMove(currProjs, oldIndex, newIndex);
            if (activeRanked) {
                setRanked(newProjects);
                rankedRef.current = newProjects;
                void saveSort(newProjects);
            } else {
                setUnranked(newProjects);
                unrankedRef.current = newProjects;
                void saveSort(rankedRef.current);
            }
        } else {
            // Cross-container moves are finalized during drag-over; persist current ranking.
            void saveSort(rankedRef.current);
        }
    };

    // dnd-kit is strange. For active/over ids, it is a number most of the time,
    // representing the ID of the item that we are hovering over.
    // However, if the user is hovering NOT on an item, it will set the ID
    // to the ID of the droppable container ?!??!
    // Strange indeed.
    function isRankedObject(id: UniqueIdentifier) {
        // If drop onto the zone (id would be string)
        if (isNaN(Number(id))) {
            return id === 'ranked';
        }

        // Otherwise if dropped onto a specific object
        const ro = rankedRef.current.find((a) => a.id === id);
        return !!ro;
    }

    const saveSort = async (projects: SortableJudgedProject[]) => {
        const ranking = projects.map((p) => p.project_id);
        const previous = lastSavedRanking.current;
        const seq = ++saveSeq.current;
        lastSavedRanking.current = ranking;

        // Save the rankings
        const saveRes = await postRequest<OkResponse>('/judge/rank', 'judge', { ranking });
        if (seq !== saveSeq.current) return;
        if (saveRes.status !== 200) {
            // Revert to the last successfully saved ranking
            if (judge) {
                const allProjects = judge.seen_projects.map((p, i) => ({ id: i + 1, ...p }));
                const rankedProjects = previous
                    .map((r) => allProjects.find((p) => p.project_id === r))
                    .filter(Boolean) as SortableJudgedProject[];
                const unrankedProjects = allProjects.filter((p) => !previous.includes(p.project_id));
                unrankedProjects.reverse();
                setRanked(rankedProjects);
                setUnranked(unrankedProjects);
                rankedRef.current = rankedProjects;
                unrankedRef.current = unrankedProjects;
                lastSavedRanking.current = previous;
            }

            // If deliberation, reload page
            if (saveRes.error.indexOf('deliberation') !== -1) {
                window.location.reload();
            }

            errorAlert(saveRes);
            return;
        }
    };

    if (!loaded) {
        return <p>Loading...</p>;
    }

    return (
        <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            onDragStart={handleDragStart}
            onDragOver={handleDragOver}
            onDragEnd={handleDragEnd}
        >
            {deliberation && (
                <p className="p-2 text-center mt-4 m-2 border-gold border-2 bg-gold/20 rounded-md">
                    Deliberation has started. You cannot change rankings or stars.
                </p>
            )}
            <h2 className="text-primary text-xl font-bold mt-4">Ranked Projects</h2>
            <p className="text-light text-sm">
                Rank as many projects as you can. Click on titles to edit scores and see details.
            </p>
            <div className="h-[1px] w-full bg-light my-2"></div>
            <Droppable
                id="ranked"
                projects={ranked}
                active={activeDropzone}
                disabled={disabled || deliberation}
            />

            <h2 className="text-primary text-xl font-bold mt-4">Unranked Projects</h2>
            <p className="text-light text-sm">
                Projects will be sorted in reverse chronological order.
            </p>
            <div className="h-[1px] w-full bg-light my-2"></div>
            <Droppable
                id="unranked"
                projects={unranked}
                active={activeDropzone}
                disabled={deliberation}
            />

            <DragOverlay>
                {activeId ? (
                    <RankItem
                        item={
                            unranked.find((p) => p.id === activeId) ??
                            (ranked.find((p) => p.id === activeId) as SortableJudgedProject)
                        }
                        ranking={ranked.findIndex((p) => p.id === activeId) + 1}
                        disabled={deliberation}
                    />
                ) : null}
            </DragOverlay>
        </DndContext>
    );
};

export default Ranking;
