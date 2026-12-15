# Backups

## Backups go to a backio agent

Set `STATIO_BACKUP_URL` to a [backio-agent] and statio posts it a gzipped `VACUUM INTO` snapshot
of the database once a day. Leave it unset and nothing is backed up. The snapshot is written to a
`backup-*` folder in the data directory and removed once sent; one left by a process killed
mid-pass is removed on the next start.

```
statio ──POST archive──▶ agent ──▶ wherever the agent was told
       (no credential)    (holds the token, names the file, prunes old ones)
```

```yaml
services:
  statio:
    image: ghcr.io/reeywhaar/statio:v1
    environment:
      STATIO_PUBLIC_URL: https://statio.example.com
      STATIO_BACKUP_URL: http://backup:8080/backup
    networks: [default, caddy]

  backup:
    image: ghcr.io/reeywhaar/backio-agent:latest
    restart: unless-stopped
    environment:
      # …destination and credential, which are the agent's business
```

Behind Caddy, statio is on both networks: Caddy reaches it on one and it reaches the agent on the
other.

**statio holds no credential, no provider, no bucket and no retention policy.** It decides when to
back up and what goes in the archive; everything after that belongs to the agent. A compromised
statio container cannot read, overwrite or delete a single existing backup. It can only hand over
one more archive.

**An archive holds every visitor's addresses and user agents**, as the database does. Keep the
backups as private as the server.

[backio-agent]: https://github.com/reeywhaar/backio/tree/main/agent

## Once a day, when something was written

An archive goes out once 24 hours have passed since the last one the agent accepted, if something
a backup is for was written since: an event, or a user, a project, an event type, a key or a
token, made, changed or deleted. A sign-in is not: losing one costs signing in again. A failed
pass is tried again an hour later.

A database that has never been backed up is backed up at start, as is one whose last archive is
more than a day old, so a new volume, or one that was down past its time, has a copy at once.
There is no heartbeat: an instance with nothing new sends nothing, and whether it is running is
`/healthz`'s question.

A day of events is what a lost volume can cost. Events arrive all day and every one would be a
reason to send, so sending when anything changed would be sending all the time.

## The snapshot is read, never written

`VACUUM INTO` runs on a reader connection. A WAL reader sees one moment and blocks nobody, so
events keep arriving while the copy is made; on the one writer connection, every event would wait
for it to finish.

## Waiting as long as the agent does

The agent answers once the archive is on the remote. statio waits up to 30 minutes, the agent's
own upload timeout, so a slow upload is not recorded as a failure for an archive that was stored
anyway. The archive is sent from a file, with its size, rather than held in memory or sent
chunked.

## Restoring is putting the file back

An archive is a gzipped tar of one member, `statio.db`, mode `0600`, with no directory entries.
Stop the container, delete `statio.db-wal` and `statio.db-shm` if they are there, since they
belong to the database being replaced and would be replayed onto the restored one, extract the
archive into the data directory, and start it: the migrations bring an older one up to date.
Browsers stay signed in, because sessions are in the same file. The country file is not in the
archive, and is fetched again.
