"""Export speed on the edited timeline; source analysis stays at original speed."""

import math


# The editor offers 0.75x-1.5x; atempo keeps the pitch natural in 0.5x-2x.
MIN_VIDEO_SPEED, MAX_VIDEO_SPEED = 0.5, 2


def validate_video_speed(speed: float) -> float:
    if type(speed) not in (int, float) or not math.isfinite(speed) or not MIN_VIDEO_SPEED <= speed <= MAX_VIDEO_SPEED:
        raise ValueError("Video speed must be between 0.5x and 2x")
    return speed


def scaled_duration_ms(duration_ms: int, speed: float) -> int:
    return round(duration_ms / validate_video_speed(speed))


def speed_video_filter(speed: float, fps: str, duration_ms: int | None = None) -> str:
    validate_video_speed(speed)
    if speed == 1:
        return "null"
    # Use a fine time base before scaling, then return to the export frame grid.
    f = f"settb=AVTB,setpts=(PTS-STARTPTS)/{speed:.8g},fps={fps}:start_time=0:round=near"
    if duration_ms:
        # With several kept pieces the frame grid can end up to a frame or two
        # before the (sped-up) edit: hold the last frame briefly, then cut the
        # picture to the exact edit length so it ends with the audio.
        f += f",tpad=stop_mode=clone:stop_duration=0.25,trim=end={duration_ms / 1000:.6f}"
    return f


def speed_audio_filter(speed: float, duration_ms: int) -> str:
    validate_video_speed(speed)
    if speed == 1:
        return ""
    # atempo preserves pitch. Its overlap windows can leave a short tail;
    # bound/pad samples to the requested duration before rebuilding the clock.
    samples = round(duration_ms * 48 / speed)
    return f"atempo={speed:.8g},apad=whole_len={samples},atrim=end_sample={samples},"
