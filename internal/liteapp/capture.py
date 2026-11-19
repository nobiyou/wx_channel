"""Private stdout protocol to the assistant. Never print raw diagnostic errors.

Frida is supplied explicitly by the caller; this helper installs no dependencies.
Only browser processes are eligible. Unknown DLLs never receive native hooks.
"""
import argparse
import hashlib
import json
import os
import pathlib
import queue
import subprocess
import sys
import threading

SUPPORTED_SHA256 = '852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48'


def emit(value):
    sys.stdout.write(json.dumps(value, ensure_ascii=True) + '\n')
    sys.stdout.flush()


def browser_pids():
    executable = pathlib.Path(os.environ['SystemRoot']) / 'System32/WindowsPowerShell/v1.0/powershell.exe'
    command = ("Get-CimInstance Win32_Process -Filter \"Name='WeChatAppEx.exe'\" | "
               "Where-Object { $_.CommandLine -and $_.CommandLine -notmatch '--type=' } | "
               'Select-Object -ExpandProperty ProcessId | ConvertTo-Json -Compress')
    result = subprocess.run([str(executable), '-NoProfile', '-NonInteractive', '-Command', command],
                            capture_output=True, timeout=12, creationflags=0x08000000)
    if result.returncode:
        raise RuntimeError('process-discovery-failed')
    value = json.loads(result.stdout.decode('utf-8-sig').strip() or '[]')
    return [value] if isinstance(value, int) else value


def main():
    sys.stdout.reconfigure(encoding='utf-8')
    parser = argparse.ArgumentParser()
    parser.add_argument('--frida-dir', required=True)
    parser.add_argument('--page-buttons', action='store_true')
    args = parser.parse_args()
    sys.path.insert(0, str(pathlib.Path(args.frida_dir).resolve()))
    try:
        import frida
        if frida.__version__ != '17.23.2':
            raise RuntimeError('unsupported-frida')
    except Exception:
        emit({'kind': 'dependency_unavailable'})
        return 2
    stop = threading.Event()
    controls = queue.Queue(maxsize=64)

    def stdin_control():
        # EOF also means the parent exited. Detach rather than leave an agent.
        for line in sys.stdin:
            if line.strip() == 'stop':
                break
            try:
                controls.put_nowait(json.loads(line))
            except Exception:
                stop.set()
                return
        stop.set()

    threading.Thread(target=stdin_control, daemon=True).start()
    device = frida.get_local_device()
    source = pathlib.Path(__file__).with_name('native.js').read_text(encoding='utf-8')
    page_source = pathlib.Path(__file__).with_name('page.js').read_text(encoding='utf-8') if args.page_buttons else ''
    source += '\nconst liteappPageSource = ' + json.dumps(page_source) + ';\n'
    source += 'const liteappSearchSource = ' + json.dumps(pathlib.Path(__file__).with_name('search.js').read_text(encoding='utf-8')) + ';\n'
    source += 'const liteappRouteSource = ' + json.dumps(pathlib.Path(__file__).with_name('route.js').read_text(encoding='utf-8')) + ';\n'
    source += pathlib.Path(__file__).with_name('native_pages.js').read_text(encoding='utf-8')
    events = queue.Queue(maxsize=32)
    blocked = set()
    attempts = {}
    while not stop.is_set():
        session = script = identity_script = None
        try:
            pids = set(browser_pids())
            blocked.intersection_update(pids)
            attempts = {pid: count for pid, count in attempts.items() if pid in pids}
            candidates = sorted(pid for pid in pids if pid not in blocked)
            if not candidates:
                if not pids:
                    emit({'kind': 'waiting_process'})
                stop.wait(3)
                continue
            pid = candidates[0]
            names = {p.pid: p.name.lower() for p in device.enumerate_processes()}
            if names.get(pid) != 'wechatappex.exe':
                blocked.add(pid)
                continue
            attempts[pid] = attempts.get(pid, 0) + 1
            emit({'kind': 'attaching', 'pid': pid})
            session = device.attach(pid)
            detached = threading.Event()
            overflow = threading.Event()
            session.on('detached', lambda *unused, signal=detached: signal.set())
            identity_script = session.create_script("rpc.exports.identify = () => { const m = Process.getModuleByName('flue.dll'); return {path:m.path, size:m.size, arch:Process.arch}; };")
            identity_script.load()
            identity = identity_script.exports_sync.identify()
            artifact = pathlib.Path(identity['path'])
            with artifact.open('rb') as stream:
                digest = hashlib.sha256()
                for block in iter(lambda: stream.read(1024 * 1024), b''):
                    digest.update(block)
            if identity['arch'] != 'x64' or artifact.name.lower() != 'flue.dll' or digest.hexdigest() != SUPPORTED_SHA256:
                emit({'kind': 'unsupported_runtime', 'pid': pid})
                blocked.add(pid)
                continue
            identity_script.unload()
            identity_script = None

            def message(value, unused, session_overflow=overflow, session_detached=detached):
                if value.get('type') == 'send':
                    payload = value.get('payload', {})
                    if payload.get('kind') not in ('response', 'ready', 'health', 'page_health', 'page_download', 'search_response'):
                        return
                else:
                    payload = {'kind': 'agent_error'}
                try:
                    events.put_nowait(payload)
                except queue.Full:
                    # Explicit failure rather than claiming successful capture.
                    session_overflow.set()
                    session_detached.set()

            script = session.create_script(source, name='wx-channel-liteapp-capture')
            script.on('message', message)
            script.load()
            while not stop.is_set() and not detached.is_set():
                try:
                    command = controls.get_nowait()
                    if command.get('kind') == 'search_request':
                        script.exports_sync.search_request(command)
                    elif command.get('kind') == 'search_cancel':
                        script.exports_sync.search_cancel(command.get('request_id'))
                    elif args.page_buttons:
                        script.exports_sync.page_ack(command)
                except queue.Empty:
                    pass
                try:
                    emit(events.get(timeout=0.25))
                except queue.Empty:
                    pass
            if overflow.is_set():
                emit({'kind': 'capture_overflow', 'pid': pid})
                blocked.add(pid)
            else:
                emit({'kind': 'detached', 'pid': pid})
        except Exception:
            emit({'kind': 'attach_failed'})
            if 'pid' in locals() and attempts.get(pid, 0) >= 3:
                blocked.add(pid)
        finally:
            if script is not None:
                try:
                    script.exports_sync.stop_pages()
                    # Best-effort immediate cleanup; each page also has a 7s lease.
                    threading.Event().wait(1)
                except Exception:
                    pass
            for agent in (script, identity_script):
                if agent is not None:
                    try:
                        agent.unload()
                    except Exception:
                        pass
            if session is not None:
                try:
                    session.detach()
                except Exception:
                    pass
            while not events.empty():
                try:
                    events.get_nowait()
                except queue.Empty:
                    break
        stop.wait(3)
    emit({'kind': 'stopped'})
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except Exception:
        emit({'kind': 'helper_failed'})
        sys.exit(1)
