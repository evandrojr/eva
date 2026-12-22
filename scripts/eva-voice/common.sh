# Ambiente do PipeWire da sessão do usuário (o runit não o define).
export XDG_RUNTIME_DIR=/run/user/$(id -u)
export PIPEWIRE_RUNTIME_DIR=$XDG_RUNTIME_DIR
export PULSE_RUNTIME_PATH=$XDG_RUNTIME_DIR/pulse
export HOME=${HOME:-/home/j}
