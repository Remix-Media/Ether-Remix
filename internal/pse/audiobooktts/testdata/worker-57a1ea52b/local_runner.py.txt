"""Private Linux child process launched by Remix; never listens on TCP."""
import os
import resource
import sys
import uvicorn

if __name__ == "__main__":
    # Address-space ceiling, not a claim of cgroup/RSS isolation from Remix.
    resource.setrlimit(resource.RLIMIT_AS, (3 * 1024**3, 3 * 1024**3))
    os.nice(10)
    uvicorn.run("server:app", uds=sys.argv[1], workers=1, limit_concurrency=16,
                access_log=False, log_level="error", timeout_graceful_shutdown=8)
