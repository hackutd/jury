import { useNavigate, useSearchParams } from 'react-router-dom';
import { Helmet } from 'react-helmet';
import Container from '../components/Container';
import JuryHeader from '../components/JuryHeader';
import { useEffect, useState } from 'react';
import Loading from '../components/Loading';
import TextInput from '../components/TextInput';
import Button from '../components/Button';
import { postRequest } from '../api';
import { errorAlert } from '../util';

const AddSelf = () => {
    const [searchParams, _] = useSearchParams({ track: '' });
    const navigate = useNavigate();
    const [loaded, setLoaded] = useState(false);
    const [code, setCode] = useState('');
    const [track, setTrack] = useState('');
    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [error, setError] = useState('');

    useEffect(() => {
        async function checkCode() {
            // Get track
            const tr = searchParams.get('track') ?? '';

            // Get code
            const paramCode = searchParams.get('code');
            if (!paramCode) {
                alert('Code not found, please re-scan the QR code or ask an organizer.');
                return;
            }

            // Get QR code
            let correctCode;
            if (tr !== '') {
                console.log(tr);
                const res = await postRequest<OkResponse>(`/qr/check/${encodeURIComponent(tr)}`, '', {
                    code: paramCode,
                });
                if (res.status !== 200) {
                    errorAlert(res);
                    return;
                }

                correctCode = res.data?.ok;
            } else {
                const res = await postRequest<OkResponse>('/qr/check', '', { code: paramCode });
                if (res.status !== 200) {
                    errorAlert(res);
                    return;
                }
                correctCode = res.data?.ok;
            }

            // Check code
            if (!correctCode) {
                alert('Invalid code, please re-scan the QR code or ask an organizer.');
                return;
            }

            setCode(paramCode);
            setTrack(tr);
            setLoaded(true);
        }

        checkCode();
    }, []);

    const createJudge = async () => {
        const trimmedName = name.trim();
        const trimmedEmail = email.trim();

        if (!trimmedName) {
            setError('Please enter your name.');
            return;
        }
        if (!trimmedEmail) {
            setError('Please enter your email address.');
            return;
        }
        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmedEmail)) {
            setError('Please enter a valid email address.');
            return;
        }

        setError('');
        setLoaded(false);

        const res = await postRequest<OkResponse>('/qr/add', '', {
            name: trimmedName,
            email: trimmedEmail,
            track,
            code,
        });
        if (res.status !== 200) {
            setError(res.error || 'Unable to add judge. Please try again.');
            setLoaded(true);
            return;
        }

        navigate('/add-self/done');

        setLoaded(true);
    };

    return (
        <>
            <Helmet>
                <title>Add Judge | Jury</title>
            </Helmet>
            <JuryHeader />
            <Container>
                <h1 className="text-3xl">Add Judge Form</h1>
                <p className="text-light mt-2 mb-8 px-4 text-center">
                    Enter your information below to add yourself to the judging system -- all you
                    need is your name and email. Once you hit submit, you will get an email with
                    your judging code.
                </p>
                <TextInput text={name} setText={setName} label="Name" large />
                <TextInput
                    text={email}
                    setText={setEmail}
                    label="Email"
                    large
                    type="email"
                    required
                    className="mt-2 mb-2"
                />
                {error && <p className="text-error mb-6 text-center px-4">{error}</p>}
                {!error && <div className="mb-6" />}
                <Button type="primary" onClick={createJudge} disabled={!loaded}>
                    Submit
                </Button>
                <Loading disabled={loaded} />
            </Container>
        </>
    );
};

export default AddSelf;
