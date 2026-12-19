// deej firmware: sends "v0|v1|...|vN" on the serial port when a slider moves, and once a second
// when nothing moves (so deej knows that the board is there and gets the exact rest values).
// It reads the sliders every 10 ms. A line goes out when a slider moved by SEND_STEP or more since
// the last line, or reached an end (0 or 1023). deej's smallest noise threshold is ~15 steps, so
// deej misses no move. The number of sliders comes from DEEJ_SLIDERS (build with -DDEEJ_SLIDERS=N).
// Pins are A0 to A(N-1); deej nuts can write other pins into analogInputs when it programs a board.
//
// Board lights (optional, from deej nuts): deej sends short lines that end with a newline.
//   L0 / L1 / L2 / L3  lights: 0 = normal (Micro/Leonardo: TX/RX light only while a slider moves, not
//                  for the once-a-second line), 1 = off, 2 = show modes, 3 = activity (TX/RX flash
//                  with every line, like the stock program)
// The mode at power-up is the digit in lightBoot ("DEEJLIGHTS=<0-3>"). deej nuts writes that digit
// into the program when it programs a board; deej sends L<n> again at every connect.
//   B<1-9>         blink the L light n times (mode 2 only)
//   P0 / P1        paused off / on (mode 2: the L light blinks slowly while paused)
// The output lines are not changed. Unknown input lines are ignored.

#ifndef DEEJ_SLIDERS
#define DEEJ_SLIDERS 5
#endif

const int NUM_SLIDERS = DEEJ_SLIDERS;
const int analogInputs[6] = {A0, A1, A2, A3, A4, A5};

int analogSliderValues[NUM_SLIDERS];
int sentSliderValues[NUM_SLIDERS];   // the values of the last line
bool sentOnce = false;
unsigned long lastSentAt = 0;
bool hostWasOpen = false;                      // Micro/Leonardo: deej had the port open
const int SEND_STEP = 4;                       // of 1023
const unsigned long HEARTBEAT_MS = 1000;       // deej treats 2 s without a line as "no data"
const unsigned long MOVE_LIGHT_MS = 300;       // normal lights: TX/RX stay usable this long after a move
unsigned long lastMoveAt = 0;
bool movedOnce = false;

// board lights state
const byte CMD_MAX = 16;
char cmdBuf[CMD_MAX];
byte cmdLen = 0;
bool cmdOverflow = false;
byte lightMode = 0;          // 0 normal, 1 off, 2 show modes, 3 activity
bool paused = false;
byte blinkHalfSteps = 0;     // remaining on/off steps of a blink sequence (2 per blink)
unsigned long blinkStepAt = 0;
bool blinkLedOn = false;
unsigned long lastTxRxAt = 0;
// volatile: stays in the image as one copy that deej nuts can find and change
volatile char lightBoot[] = "DEEJLIGHTS=0";

void setup() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    pinMode(analogInputs[i], INPUT);
  }
  pinMode(LED_BUILTIN, OUTPUT);
  digitalWrite(LED_BUILTIN, LOW);

  Serial.begin(9600);

  byte d = lightBoot[11] - '0';
  if (d <= 3) {
    setLightMode(d);
  }
}

void loop() {
  updateSliderValues();
  if (shouldSend()) {
    sendSliderValues();
    for (int i = 0; i < NUM_SLIDERS; i++) {
      sentSliderValues[i] = analogSliderValues[i];
    }
    sentOnce = true;
    lastSentAt = millis();
  }
  handleSerialInput();
  updateLights();
  delay(10);
}

void updateSliderValues() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    analogSliderValues[i] = analogRead(analogInputs[i]);
  }
}

// true when a slider moved enough, reached an end, or the heartbeat is due
bool shouldSend() {
  // Micro/Leonardo: Serial is true while a program has the port open. send at once when deej
  // opens it, so deej does not wait for the heartbeat (Uno/Nano reset on open and send at start)
  bool hostOpen = (bool)Serial;
  bool justOpened = hostOpen && !hostWasOpen;
  hostWasOpen = hostOpen;
  bool moved = false;
  for (int i = 0; i < NUM_SLIDERS; i++) {
    int now = analogSliderValues[i];
    int last = sentSliderValues[i];
    if (abs(now - last) >= SEND_STEP || ((now == 0 || now == 1023) && now != last)) {
      moved = true;
      break;
    }
  }
  if (moved) {
    lastMoveAt = millis();
    movedOnce = true;
  }
  return moved || justOpened || !sentOnce || millis() - lastSentAt >= HEARTBEAT_MS;
}

void sendSliderValues() {
  String builtString = String("");

  for (int i = 0; i < NUM_SLIDERS; i++) {
    builtString += String((int)analogSliderValues[i]);

    if (i < NUM_SLIDERS - 1) {
      builtString += String("|");
    }
  }

  Serial.println(builtString);
}

// reads the bytes that are waiting (never blocks) and runs a command at each newline
void handleSerialInput() {
  while (Serial.available() > 0) {
    int c = Serial.read();
    if (c < 0) {
      break;
    }
    if (c == '\n') {
      if (!cmdOverflow) {
        runCommand();
      }
      cmdLen = 0;
      cmdOverflow = false;
    } else if (c != '\r') {
      if (cmdLen < CMD_MAX) {
        cmdBuf[cmdLen++] = (char)c;
      } else {
        cmdOverflow = true;
      }
    }
  }
}

void runCommand() {
  if (cmdLen != 2 || cmdBuf[1] < '0' || cmdBuf[1] > '9') {
    return;
  }
  byte n = cmdBuf[1] - '0';
  switch (cmdBuf[0]) {
    case 'L':
      if (n <= 3) {
        setLightMode(n);
      }
      break;
    case 'B':
      if (n >= 1 && lightMode == 2) {
        blinkHalfSteps = n * 2;
        blinkLedOn = false;
        blinkStepAt = millis();
      }
      break;
    case 'P':
      if (n <= 1) {
        paused = (n == 1);
      }
      break;
  }
}

void setLightMode(byte mode) {
  lightMode = mode;
  blinkHalfSteps = 0;
  digitalWrite(LED_BUILTIN, LOW);
  setTxRxLeds(mode == 0 || mode == 3);
}

// TX and RX LEDs (Micro, Leonardo): pins as inputs without pull-up cannot sink current, so the
// LEDs stay dark even when the core writes to them. Other boards: nothing to do.
void setTxRxLeds(bool normal) {
#if defined(__AVR_ATmega32U4__)
  if (normal) {
    DDRD |= (1 << 5);
    DDRB |= (1 << 0);
  } else {
    DDRD &= ~(1 << 5);
    DDRB &= ~(1 << 0);
    PORTD &= ~(1 << 5);
    PORTB &= ~(1 << 0);
  }
#endif
}

void updateLights() {
  unsigned long now = millis();
  if (lightMode == 3) {
    // activity: the TX/RX lights stay as the USB code drives them (flash with every line)
    return;
  }
  if (lightMode == 0) {
    // normal: the TX/RX lights show slider moves only. before, the TX light flashed at every
    // once-a-second line. the lines still go out; only the lights stay dark
    setTxRxLeds(movedOnce && now - lastMoveAt < MOVE_LIGHT_MS);
    return;
  }

  // repeat the TX/RX trick now and then, in case the USB code changed the pins
  if (now - lastTxRxAt >= 500) {
    lastTxRxAt = now;
    setTxRxLeds(false);
  }

  if (lightMode != 2) {
    return;
  }

  if (blinkHalfSteps > 0) {
    // a blink sequence: 150 ms on, 150 ms off
    if ((long)(now - blinkStepAt) >= 0) {
      blinkLedOn = !blinkLedOn;
      digitalWrite(LED_BUILTIN, blinkLedOn ? HIGH : LOW);
      blinkHalfSteps--;
      blinkStepAt = now + 150;
    }
  } else if (paused) {
    // slow blink: 1 s period
    digitalWrite(LED_BUILTIN, ((now / 500) % 2) ? HIGH : LOW);
  } else {
    digitalWrite(LED_BUILTIN, LOW);
  }
}
