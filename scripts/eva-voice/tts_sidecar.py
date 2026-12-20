#!/home/j/.local/share/eva-voice/venv/bin/python
"""Substitui o sidecar Piper do EVA: mesma CLI (--model --output --speed --pause -- texto).
TTS neural gratuito da Microsoft (edge-tts, pt-BR-FranciscaNeural), reserva gTTS.
Gera WAV. Falhou tudo: aviso escrito na conversa e saída com erro."""
import argparse, asyncio, os, subprocess, sys, tempfile
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import evanotice

VOICE = os.environ.get("EVA_TTS_VOICE", "pt-BR-FranciscaNeural")

def to_wav(mp3, out, vol_db):
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", mp3, "-ar", "22050", "-ac", "1",
                    "-af", f"volume={vol_db}dB,alimiter=limit=0.95", out], check=True)

async def edge(text, mp3, rate):
    import edge_tts
    await asyncio.wait_for(edge_tts.Communicate(text, VOICE, rate=rate, volume="+50%").save(mp3), 25)

def gtts(text, mp3):
    from gtts import gTTS
    gTTS(text, lang="pt", tld="com.br", slow=False).save(mp3)

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model"); ap.add_argument("--output", required=True)
    ap.add_argument("--speed", type=float, default=0.85); ap.add_argument("--pause", type=float, default=0.5)
    ap.add_argument("text", nargs="*")
    a = ap.parse_args()
    text = " ".join(a.text).strip()
    if not text:
        return 2
    rate = f"{round((a.speed - 1) * 100):+d}%"
    with tempfile.TemporaryDirectory() as d:
        mp3 = os.path.join(d, "o.mp3")
        try:
            asyncio.run(edge(text, mp3, rate))
            to_wav(mp3, a.output, 3)
            return 0
        except Exception as exc:
            sys.stderr.write(f"edge-tts: {exc}\n")
        try:
            gtts(text, mp3)
            to_wav(mp3, a.output, 3)
            return 0
        except Exception as exc:
            sys.stderr.write(f"gtts: {exc}\n")
    evanotice.notice("A voz está indisponível agora (sem conexão com o serviço de fala). A resposta está escrita aqui na tela.")
    return 1

sys.exit(main())
