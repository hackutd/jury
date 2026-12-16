---
sidebar_position: 3
---

# Environmental Variables

This page lists the backend/runtime environment variables used by Jury.

| Variable | Required | Default | Purpose |
|---|---|---:|---|
| `JURY_ADMIN_PASSWORD` | Yes | - | Password for admin login / admin API auth. |
| `MONGODB_URI` | Yes | - | MongoDB connection string. |
| `MONGODB_DB_NAME` | No | `jury` | MongoDB database name (allows multiple Jury instances on one cluster). |
| `JURY_NAME` / `VITE_JURY_NAME` | No* | `Jury` | Display name used in emails/UI. Docker Compose maps `JURY_NAME` to `VITE_JURY_NAME`; set `VITE_JURY_NAME` for non-Docker/server-only runs. |
| `PORT` | No | `8080` (or compose-mapped) | Backend listen port. |
| `EMAIL_FROM` | Yes | - | Sender email address. |
| `EMAIL_FROM_NAME` | SMTP alt / SendGrid group | `Jury` | Sender display name (required for the SendGrid config group; also used by SMTP sender name fallback). |
| `EMAIL_HOST` | SMTP group | - | SMTP host (use together with SMTP username/password). |
| `EMAIL_PORT` | SMTP group | `587` | SMTP port. |
| `EMAIL_USERNAME` | SMTP group | - | SMTP username. |
| `EMAIL_PASSWORD` | SMTP group | - | SMTP password. |
| `SENDGRID_API_KEY` | SendGrid group | - | SendGrid API key (alternative to SMTP group). |

The `JURY_NAME` and `JURY_ADMIN_PASSWORD` values are used for local development/admin access. For development, the values don't matter much, but you should remember your admin password to log in.

If you are using MongoDB Atlas, fill in `MONGODB_URI` using the [MongoDB Atlas getting started guide](https://www.mongodb.com/docs/atlas/getting-started/). This is the recommended way to run the application locally. If you are instead running MongoDB locally with the provided Docker Mongo setup, define `MONGODB_USER` and `MONGODB_PASS` (and keep `MONGODB_DB_NAME` aligned if you changed it) -- see the [contributing page](/docs/contributing#with-docker--local-database) for details.

Email configuration must include either the SMTP group (`EMAIL_HOST`, `EMAIL_USERNAME`, `EMAIL_PASSWORD`) or the SendGrid group (`SENDGRID_API_KEY`, `EMAIL_FROM_NAME`). For email provider setup details, see [Deploying for your Hackathon](/docs/usage/deploy#email-hosting).

Finally, `PORT` is optional -- specify it if you want to run/connect on a different port.
