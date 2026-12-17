#include <Arduino.h>
#include <WiFi.h>
#include <WiFiClientSecure.h>
#include <HTTPClient.h>
#include <ArduinoJson.h>
#include <Adafruit_SSD1306.h>
#include "config.h"

constexpr int leds[] = {13, 14, 25, 26};
constexpr int buttons[] = {32, 33};
constexpr int buzzer = 27;
Adafruit_SSD1306 screen(128, 64, &Wire, -1);
int lastTerm = -1;
uint32_t nextPoll, buzzUntil;
bool buzzing, pressed[2];
WiFiClientSecure tls;  // global so the TLS session survives between polls
HTTPClient http;

bool request(const char *path, const char *body, JsonDocument &doc) {
  if (WiFi.status() != WL_CONNECTED || time(nullptr) < 1700000000) return false;
  if (!http.begin(tls, String(CONSOLE_URL) + path)) return false;
  http.setTimeout(3000);
  http.addHeader("Authorization", String("Bearer ") + DEVICE_TOKEN);
  http.addHeader("Content-Type", "application/json");
  int code = body ? http.POST(String(body)) : http.GET();
  bool ok = code == 200 && !deserializeJson(doc, http.getString());
  if (!ok) Serial.printf("Request failed (%d)\n", code);
  http.end();
  if (!ok) tls.stop();  // reconnect cleanly next time
  return ok;
}

void message(const char *text) {
  screen.clearDisplay();
  screen.setCursor(0, 0);
  screen.println(text);
  screen.display();
}

void pollLab() {
  JsonDocument doc;
  if (!request("/status", nullptr, doc) || doc["nodes"].size() != 3 ||
      !doc["term"].is<int>() || !doc["leader"].is<int>()) {
    for (int led : leds) digitalWrite(led, LOW);
    message("Waiting for lab");
    return;
  }
  int up = 0;
  for (int i = 0; i < 3; i++) {
    JsonVariant node = doc["nodes"][i];
    bool healthy = node["up"].as<bool>() && !node["paused"].as<bool>();
    digitalWrite(leds[i], healthy);
    up += healthy;
  }
  int leader = doc["leader"], term = doc["term"];
  digitalWrite(leds[3], up >= 2 && leader >= 0);
  screen.clearDisplay();
  screen.setCursor(0, 0);
  screen.printf("ARENA    %d/3 up\n\nLeader %d   Term %d\nLast %.1f ms\n",
                up, leader, term, doc["latency_ms"].as<float>());
  float risk = doc["risk"] | -1.0f;
  if (risk >= 0) screen.printf("Risk %.0f%%\n", risk * 100);
  screen.println(doc["running"].as<bool>() ? "RUNNING" : (doc["verdict"] | ""));
  screen.display();
  if (leader >= 0) {
    if (lastTerm >= 0 && term != lastTerm) {
      digitalWrite(buzzer, HIGH);
      buzzing = true;
      buzzUntil = millis() + 120;
    }
    lastTerm = term;
  }
}

void setup() {
  Serial.begin(115200);
  for (int led : leds) pinMode(led, OUTPUT);
  for (int pin : buttons) pinMode(pin, INPUT_PULLUP);
  pinMode(buzzer, OUTPUT);
  if (!screen.begin(SSD1306_SWITCHCAPVCC, 0x3C)) {
    Serial.println("OLED initialization failed");
    while (true) delay(1000);
  }
  screen.setTextColor(SSD1306_WHITE);
  screen.setTextSize(1);
  message("Connecting...");
  tls.setCACert(ROOT_CA);
  http.setReuse(true);
  WiFi.mode(WIFI_STA);
  WiFi.setAutoReconnect(true);
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
  configTime(0, 0, "pool.ntp.org", "time.google.com");
}

void loop() {
  if (buzzing) {
    if (int32_t(millis() - buzzUntil) >= 0) {
      digitalWrite(buzzer, LOW);
      buzzing = false;
    }
    delay(5);
    return;
  }
  for (int i = 0; i < 2; i++) {
    bool down = digitalRead(buttons[i]) == LOW;
    if (down && !pressed[i]) {
      JsonDocument reply;
      bool ok = request("/run", i ? R"({"scenario":"quorum"})" :
                                   R"({"scenario":"failover"})", reply);
      message(ok ? "Started" : "Run failed");
      nextPoll = millis() + 500;
    }
    pressed[i] = down;
  }
  if (int32_t(millis() - nextPoll) >= 0) {
    pollLab();
    nextPoll = millis() + 500;
  }
  delay(30);
}
