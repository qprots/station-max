#!/system/bin/sh
export LD_PRELOAD=/odm/lib/libpdm_shim.so
exec /odm/bin/audio_hal_real "$@"
