import { useEffect, useState } from 'react';
import { Helmet } from 'react-helmet';
import JuryHeader from '../../components/JuryHeader';
import Loading from '../../components/Loading';
import { errorAlert } from '../../util';
import { getRequest } from '../../api';
import ToTopButton from '../../components/ToTopButton';
import Button from '../../components/Button';

const PAGE_SIZE = 500;

const AdminLog = () => {
    const [log, setLog] = useState('');
    const [offset, setOffset] = useState(0);
    const [total, setTotal] = useState(0);
    const [loaded, setLoaded] = useState(false);

    useEffect(() => {
        async function fetchLog() {
            setLoaded(false);
            const res = await getRequest<Log>(
                `/admin/log?offset=${offset}&limit=${PAGE_SIZE}`,
                'admin'
            );
            if (res.status !== 200) {
                errorAlert(res);
                return;
            }

            setLog(res.data?.log || '');
            setTotal(res.data?.total ?? 0);
            setOffset(res.data?.offset ?? offset);
            setLoaded(true);
        }

        fetchLog();
    }, [offset]);

    const hasPrevious = offset > 0;
    const hasNext = offset + PAGE_SIZE < total;
    const firstShown = total === 0 ? 0 : offset + 1;
    const lastShown = Math.min(offset + PAGE_SIZE, total);

    return (
        <>
            <Helmet>
                <title>Audit Log | Admin | Jury</title>
            </Helmet>
            <JuryHeader isAdmin withLogout withBack />
            <div className="ml-4 mt-4">
                <h1 className="text-2xl text-primary">Audit Log</h1>
                <p className="text-light">
                    Here you can see a log of everything that has happened in the system.
                </p>
            </div>
            <div className="w-auto m-4 p-4 border-2 border-lightest rounded-md overflow-x-auto">
                <pre className="w-full text-sm md:text-md">{log}</pre>
            </div>
            <div className="flex flex-wrap items-center gap-4 m-4">
                <Button
                    type="outline"
                    onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                    disabled={!hasPrevious}
                >
                    Previous
                </Button>
                <span className="text-light">
                    Showing {firstShown}–{lastShown} of {total} entries
                </span>
                <Button
                    type="outline"
                    onClick={() => setOffset(offset + PAGE_SIZE)}
                    disabled={!hasNext}
                >
                    Next
                </Button>
            </div>
            <Loading disabled={loaded} />
            <ToTopButton />
        </>
    );
};

export default AdminLog;
