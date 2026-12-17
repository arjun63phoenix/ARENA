# Physical console

**Unverified:** neither the hardware nor live Telegram delivery has been tested.

Use an ESP32 DevKit, 3.3 V logic and common ground.

| Device | GPIO | Behavior |
|---|---|---|
| LEDs through 330 Ω to ground | 13, 14, 25 | Nodes 0–2 reachable and unpaused |
| Fourth LED | 26 | Reachable majority plus observed leader |
| SSD1306 128×64 at 0x3C | SDA 21, SCL 22 | Leadership, timing, risk |
| Momentary buttons to ground | 32, 33 | Failover, quorum |
| Active buzzer via rated transistor driver | 27 | Pulse when leader term changes |

1. Keep port 7300 private. On the controller host, use a trusted HTTPS
   reverse proxy on a restricted network. Allow only GET /status and
   POST /run from the board. Forward Authorization. Use a DNS name matching
   the certificate. Enable NTP and Wi-Fi for the board.
2. Set WIFI_SSID, WIFI_PASSWORD, DEVICE_TOKEN (also
   set it for the controller; it must differ from the other tokens), CONSOLE_URL (HTTPS origin with
   no trailing slash) and CA_FILE (path to the PEM signing root) in the
   build shell. From console/esp32, run `python3 configure.py`,
   `pio run`, then `pio run -t upload`. PlatformIO Core is required.
   The generated header and firmware contain credentials. Protect the
   device, discard local builds after provisioning and rotate DEVICE_TOKEN
   on device loss. Never commit config.h or .pio.
3. Compare the OLED with authenticated /status. Hold each button through
   a poll. During failover check the dead LED, term change and buzzer.
   During quorum loss check the fourth LED turns off. Unplug the network
   and verify the waiting message. LEDs are reachability indicators,
   not a consensus guarantee.

For Telegram create a dedicated bot with BotFather, start it from the
intended private chat and set TELEGRAM_TOKEN and the numeric
TELEGRAM_CHAT_ID. Use a dedicated bot without a webhook. From the repo
root with LAB_TOKEN set, run `python -m console.bot`. Send /status and
/run failover. Expect a run ID, state changes and final verdict. A second
chat should receive no response. Polling can miss brief transitions and
pending authorized commands can be delivered after a restart.
