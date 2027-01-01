![](https://media.charlesleifer.com/blog/photos/hueystore-0.png)

# hueystore

Storage server for [huey](https://github.com/coleifer/huey) task queue.

Provides:

* Durable storage layer for huey
* Low-latency blocking operations for dequeue and result notification
* Optional task leases and acks with a dead-letter queue
* Automatic log compaction
* Simple to run

## Installing

From source:

```
go install github.com/coleifer/hueystore/cmd/hueystore@latest
```

Release binaries available on the [releases](https://github.com/coleifer/hueystore/releases)
page.

Docker:

```
docker pull ghcr.io/coleifer/hueystore
```

## Running

```
hueystore -dir /var/lib/hueystore
```

| Flag | Default | |
|---|---|---|
| `-addr` | `127.0.0.1:6377` | listen address, or `unix:/path` for a [unix socket](#unix-socket) |
| `-dir` | `data` | data directory, created if missing, empty for in-memory |
| `-fsync` | `everysec` | how often the log is synced: `always`, `everysec` or `never` |
| `-leasetimeout` | `5m` | how long a worker may hold a task before it is dead-lettered |
| `-compactmin` | `16` | log size, in MB, before automatic compaction |
| `-maxevents` | `10000` | stats events held for each huey instance, 0 for none |
| `-password` | | password clients must send, see [below](#password) |
| `-memory` | `false` | run in-memory with no append log |
| `-debug` | `false` | log debug messages |
| `-version` | | print the version and exit |

### In memory

```
hueystore -memory
```

To run in-memory, specify `-memory` (or `-dir ""`).

### Unix socket

```
hueystore -addr unix:/run/hueystore/hueystore.sock
```

Only the socket's owner and group can connect. Point huey at it with a url:

```python
huey = HueyStoreHuey('myapp', url='unix:///run/hueystore/hueystore.sock')

# With a password.
huey = HueyStoreHuey('myapp', url='unix://:secret@/run/hueystore/hueystore.sock')
```

### Password

```
HUEYSTORE_PASSWORD=secret hueystore
```

Clients must then send the password before any other command. It can also be
given with `-password`, but flags are visible to other users in `ps`.

Set a password whenever the port can be reached from other machines. Huey uses
pickle by default, so anyone who can enqueue a task can run code on the workers.
The connection is not encrypted.

### Docker

```
docker run -d --name hueystore -p 6377:6377 -v hueystore-data:/data \
    -e HUEYSTORE_PASSWORD=secret ghcr.io/coleifer/hueystore
```

The container listens on `0.0.0.0:6377` and writes the log to `/data`.

To run in-memory:

```
docker run --rm -p 6377:6377 ghcr.io/coleifer/hueystore -memory
```

### systemd

`/etc/systemd/system/hueystore.service`:

```ini
[Unit]
Description=hueystore
After=network.target

[Service]
ExecStart=/usr/local/bin/hueystore -addr 127.0.0.1:6377 -dir /var/lib/hueystore
DynamicUser=yes
StateDirectory=hueystore
Restart=on-failure
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

```
systemctl daemon-reload
systemctl enable --now hueystore
journalctl -u hueystore -f
```

`StateDirectory` creates `/var/lib/hueystore` and gives write access to the
service.

## Use with huey

Since `hueystore` uses the Redis RESP2 protocol, the `redis` python client is
required.

```python
from huey.contrib.hueystore import HueyStoreHuey

huey = HueyStoreHuey('myapp', host='127.0.0.1', port=6377)
```

| Option | Default | |
|---|---|---|
| `blocking` | `True` | wait on the server for tasks instead of polling |
| `read_timeout` | `1` | seconds a worker waits for a task before checking for shutdown |
| `result_ttl` | `None` | seconds before a task result expires, `None` for never |
| `acks` | `False` | acknowledge tasks after they run, see below (requires `blocking`) |
| `lease_timeout` | `None` | seconds a worker may hold a task, `None` for the server's `-leasetimeout` |

Connection options (`host`, `port`, `password`, `url`, `connection_pool`) are
passed to redis-py.

### Acknowledgments and the dead-letter queue

By default a task is removed when a worker dequeues it. If the worker dies
mid-task, the task is lost.

With `acks=True`, a dequeued task is instead leased and the worker acknowledges
it after it runs. If the lease runs out first, the task moves to the
dead-letter queue, where it can be inspected and requeued:

```python
huey = HueyStoreHuey('myapp', acks=True, lease_timeout=600)

huey.storage.dlq_size()
huey.storage.dlq_items()
huey.storage.dlq_requeue()  # Requeue all, or pass a count.
huey.storage.flush_dlq()

# Requeue or discard a single task.
for data, receipt in huey.storage.dlq_items(receipts=True):
    if should_retry(data):
        huey.storage.dlq_requeue(receipt=receipt)
    else:
        huey.storage.ack(receipt)
```

Tasks still run at most once on their own, but a task in the dead-letter queue
may be inspected and re-enqueued.

Long-running tasks can extend their leases from inside the task:

```python
@huey.task(context=True)
def build_report_for_sales(task=None):
    for chunk in work():
        process(chunk)
        huey.touch(task)  # Set lease to `lease_timeout` from now.
```

If the lease was already lost, `touch` returns `False`.

## Durability

Unless the server runs [in memory](#in-memory), all changes are appended to
a log in `-dir` before the server replies. On startup the server replays the
log, and automatically compacts it while running.

| `-fsync` | Data lost on power failure |
|---|---|
| `always` | none |
| `everysec` | up to one second |
| `never` | whatever the OS had not yet written |

Process crashes, including `kill -9`, lose nothing regardless of setting.

If the log cannot be written or synced, the server refuses further writes until
it is restarted. Reads still work, and `INFO` reports `writes_disabled:1`.

The log is compacted automatically once it reaches `-compactmin` and has
doubled in size since the last compaction. To compact manually:

```
redis-cli -p 6377 COMPACT
```

## Commands

Since hueystore uses the RESP2 protocol, you can use a regular Redis client:

```
redis-cli -p 6377 QLEN myapp
```

`name` is the huey instance name. Timeouts, TTLs and lease lengths are in
milliseconds, while schedule timestamps are integers chosen by the client (huey
uses microseconds since the epoch).

| Queue | |
|---|---|
| `ENQ name priority data` | enqueue |
| `DEQ name` | dequeue, or nil |
| `BDEQ name [timeout]` | dequeue, waiting up to `timeout` (0 or none waits forever) |
| `QLEN name` | queue length |
| `QITEMS name [limit]` | peek in pop order |
| `QFLUSH name` | empty the queue |

| Leases | |
|---|---|
| `BLEASE name [timeout] [lease]` | dequeue into a lease, reply `[id, data]` |
| `ACK name id` | acknowledge a lease, or discard a dead letter |
| `TOUCH name id lease` | extend a lease to `lease` from now (0 for the default) |
| `LEASEITEMS name [limit]` | leased tasks, oldest first, reply `[id, data, deadline, ...]`, deadlines in ms since the epoch |
| `DLQLEN name` | dead-letter queue length |
| `DLQITEMS name [limit] [ids]` | peek at dead letters, reply `[id, data, ...]` if `ids` is not 0 |
| `DLQREQUEUE name [count] [id]` | move dead letters back to the queue, or only `id` if given |
| `DLQFLUSH name` | empty the dead-letter queue |

| Schedule | |
|---|---|
| `SADD name ts data [priority]` | schedule at timestamp `ts` |
| `SENQ name ts` | enqueue and return everything due by `ts` |
| `SREAD name ts` | remove and return everything due by `ts` |
| `SLEN name` | schedule length |
| `SITEMS name [limit]` | peek, soonest first |
| `SFLUSH name` | empty the schedule |

| Results | |
|---|---|
| `PUT name key value [ttl]` | store, expiring after `ttl` |
| `PUTNX name key value [ttl]` | store only if absent, reply 1 or 0 |
| `PEEK name key` | read |
| `POP name key` | read and remove |
| `MPEEK name key [key ...]` | read many |
| `HAS name key` | 1 or 0 |
| `DEL name key` | remove, reply 1 or 0 |
| `WAIT name key [timeout]` | wait for a key to exist, reply 1 or 0 |
| `RLEN name` | number of keys |
| `RITEMS name` | every key and value |
| `RFLUSH name` | remove every key |

| Counters | |
|---|---|
| `INCR name key amount` | add `amount`, reply the new value |
| `CDEL name key` | remove a counter |
| `CFLUSH name` | remove every counter |

| Stats | |
|---|---|
| `EADD name data [data ...]` | add events, reply the number of the last one |
| `EREAD name after` | events numbered above `after`, reply `[last, data, ...]` |
| `ELEN name` | number of events held |
| `EFLUSH name` | remove every event |
| `MARK name key value [ttl]` | mark a task as running |
| `UNMARK name key` | remove a mark, reply 1 or 0 |
| `MARKS name` | every key and value |

Events and marks are kept in memory only. They are never written to the log,
and are gone after a restart. Once `-maxevents` are held, each new event
replaces the oldest.

| Server | |
|---|---|
| `PING` | `PONG` |
| `AUTH [username] password` | log in, the username is ignored |
| `FLUSHALL name` | remove everything for `name` |
| `INFO` | server and per-instance counts, one `key:value` per line |
| `MONITOR` | show every command that changes something, as it happens |
| `COMPACT` | compact the log now |

redis-py parses the reply to `INFO` into a dict:

```python
info = huey.storage.cmd('INFO')
info['clients']                    # Connected clients.
info['instance_myapp']['queue']    # Tasks waiting to run.
info['instance_myapp']['waiting']  # Workers waiting for a task.
```

Special characters in an instance name are percent-encoded.

`LEASE`, `PUTAT`, `TOUCHAT`, `DLQ`, `DLQADD`, `LEASEADD` and `SETLEASEID`
are written to the log and replayed at startup. Clients do not need them.

## Build

```
make build  # bin/hueystore
make test
```
