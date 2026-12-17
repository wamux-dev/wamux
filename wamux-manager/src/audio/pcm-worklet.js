/* global AudioWorkletProcessor, registerProcessor, sampleRate */

// AudioWorklet processor for the call media bridge. It captures mono input,
// resamples it linearly to 16 kHz (the bridge's PCM16LE format) in 60 ms
// frames (960 samples), and posts the Int16Array buffer back to the main
// thread. Running the capture in an AudioWorklet avoids the deprecated
// ScriptProcessorNode and its main-thread jitter.
class WamuxPcmProcessor extends AudioWorkletProcessor {
  constructor(options) {
    super();
    const po = (options && options.processorOptions) || {};
    this.frameSamples = po.frameSamples || 960;
    this.ratio = po.ratio || sampleRate / 16000;
    this.input = [];
    this.muted = false;
    this.port.onmessage = (event) => {
      const data = event.data || {};
      if (data.type === 'mute') {
        this.muted = !!data.muted;
        if (this.muted) this.input = [];
      }
    };
  }

  process(inputs) {
    if (this.muted) return true;
    const channel = inputs[0] && inputs[0][0];
    if (!channel || channel.length === 0) return true;
    for (let i = 0; i < channel.length; i++) this.input.push(channel[i]);

    const need = Math.ceil(this.frameSamples * this.ratio);
    while (this.input.length >= need) {
      const pcm = new Int16Array(this.frameSamples);
      for (let i = 0; i < this.frameSamples; i++) {
        const pos = i * this.ratio;
        const lo = Math.floor(pos);
        const hi = Math.min(lo + 1, this.input.length - 1);
        const frac = pos - lo;
        const v = this.input[lo] * (1 - frac) + this.input[hi] * frac;
        pcm[i] = Math.max(-32768, Math.min(32767, Math.round(v * 32767)));
      }
      this.input.splice(0, need);
      this.port.postMessage(pcm.buffer, [pcm.buffer]);
      // Bound the accumulator if the main thread stops draining it.
      if (this.input.length > need * 10) {
        this.input.splice(0, this.input.length - need);
      }
    }
    return true;
  }
}

registerProcessor('wamux-pcm', WamuxPcmProcessor);
