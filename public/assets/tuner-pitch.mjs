export const IN_TUNE_CENTS=5;
export const midiFrequency=midi=>440*2**((midi-69)/12);

export function tuningReading(frequency,targetMidi){
 if(!Number.isFinite(frequency)||frequency<=0||!Number.isInteger(targetMidi))return null;
 const midi=69+12*Math.log2(frequency/440);
 const nearest=Math.round(midi);
 const names=['C','C♯','D','D♯','E','F','F♯','G','G♯','A','A♯','B'];
 const cents=1200*Math.log2(frequency/midiFrequency(targetMidi));
 return {frequency,note:names[((nearest%12)+12)%12]+(Math.floor(nearest/12)-1),cents,direction:Math.abs(cents)>300?'far':Math.abs(cents)<=IN_TUNE_CENTS?'in-tune':cents<0?'flat':'sharp'};
}

export function detectPitch(samples,sampleRate){
 if(!samples||samples.length<2048||!Number.isFinite(sampleRate)||sampleRate<8000||sampleRate>192000)return null;
 let mean=0,energy=0,clipped=0;
 for(const value of samples){if(!Number.isFinite(value))return null;mean+=value;if(Math.abs(value)>=.99)clipped++;}
 mean/=samples.length;
 for(const value of samples)energy+=(value-mean)**2;
 const rms=Math.sqrt(energy/samples.length);
 if(rms<.005||clipped>samples.length*.05)return null;
 if(sampleRate>48000){
  const stride=Math.ceil(sampleRate/48000),reduced=new Float32Array(Math.floor(samples.length/stride));
  for(let i=0;i<reduced.length;i++){
   for(let j=0;j<stride;j++)reduced[i]+=samples[i*stride+j]/stride;
  }
  return detectPitch(reduced,sampleRate/stride);
 }
 const size=Math.floor(samples.length/2);
 const minLag=Math.max(2,Math.floor(sampleRate/600));
 const maxLag=Math.min(size-1,Math.ceil(sampleRate/60));
 if(minLag>=maxLag)return null;
 const difference=new Float64Array(maxLag+1);
 let running=0;
 for(let lag=1;lag<=maxLag;lag++){
  let sum=0;
  for(let i=0;i<size;i++){const delta=samples[i]-samples[i+lag];sum+=delta*delta;}
  running+=sum;
  difference[lag]=running?sum*lag/running:1;
 }
 for(let lag=minLag;lag<maxLag;lag++){
  if(difference[lag]>=.15)continue;
  while(lag+1<maxLag&&difference[lag+1]<difference[lag])lag++;
  const left=difference[lag-1],center=difference[lag],right=difference[lag+1];
  const divisor=2*(2*center-left-right);
  const offset=divisor?(right-left)/divisor:0;
  const frequency=sampleRate/(lag+Math.max(-1,Math.min(1,offset)));
  if(frequency<60||frequency>600)return null;
  return {frequency,confidence:1-center,rms};
 }
 return null;
}
