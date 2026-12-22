"""Escreve um aviso do EVA na conversa 'voz' (aparece na UI web), no máx. 1 a cada 60 s."""
import json, os, time

def notice(msg):
    home = os.path.expanduser("~")
    stamp = os.path.join(home, ".eva", "voice_notice_at")
    try:
        if time.time() - os.path.getmtime(stamp) < 60:
            return
    except OSError:
        pass
    path = os.path.join(home, ".eva", "conversations", "voz.json")
    try:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        try:
            msgs = json.load(open(path, encoding="utf-8")) or []
        except (OSError, ValueError):
            msgs = []
        msgs.append({"role": "assistant", "content": "⚠️ " + msg})
        json.dump(msgs, open(path, "w", encoding="utf-8"), ensure_ascii=False)
        open(stamp, "w").close()
    except OSError:
        pass
