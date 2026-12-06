// deej firmware: sends "v0|v1|...|vN" on the serial port every 10 ms.
// The number of sliders comes from DEEJ_SLIDERS (build with -DDEEJ_SLIDERS=N). Pins are A0 to A(N-1).

#ifndef DEEJ_SLIDERS
#define DEEJ_SLIDERS 5
#endif

const int NUM_SLIDERS = DEEJ_SLIDERS;
const int analogInputs[6] = {A0, A1, A2, A3, A4, A5};

int analogSliderValues[NUM_SLIDERS];

void setup() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    pinMode(analogInputs[i], INPUT);
  }

  Serial.begin(9600);
}

void loop() {
  updateSliderValues();
  sendSliderValues();
  delay(10);
}

void updateSliderValues() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    analogSliderValues[i] = analogRead(analogInputs[i]);
  }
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
