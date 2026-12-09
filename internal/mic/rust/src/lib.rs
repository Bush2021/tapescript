//! The microphone, through cpal.

mod mygo;

use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use cpal::{ErrorKind, FromSample, Sample, SampleFormat, SizedSample};
use mygo::*;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::Arc;
use std::thread;
use std::time::Duration;

pub fn make_microphone() -> Result<Arc<dyn Microphone>, Error> {
    Ok(Arc::new(Cpal))
}

struct Cpal;

impl Microphone for Cpal {
    fn devices(&self) -> Result<Vec<String>, Error> {
        let devices = cpal::default_host().input_devices().map_err(Error::other)?;
        Ok(devices.filter_map(|d| name(&d)).collect())
    }

    fn record(&self, _ctx: &Context, name: String) -> Stream<Result<Chunk, Error>> {
        let (tx, rx) = mpsc::channel();
        let stop = Arc::new(AtomicBool::new(false));
        let held = stop.clone();
        // A cpal stream is not Send on every host: it lives and ends on a
        // thread of its own.
        thread::spawn(move || {
            if let Err(e) = run(&name, &tx, &held) {
                let _ = tx.send(Err(e));
            }
        });
        stream_of(Recording { rx, stop })
    }
}

fn name(d: &cpal::Device) -> Option<String> {
    d.description().ok().map(|x| x.name().to_string())
}

/// device is the input device of the name, or the default one.
fn device(name: &str) -> Option<cpal::Device> {
    let host = cpal::default_host();
    if !name.is_empty() {
        if let Ok(mut all) = host.input_devices() {
            if let Some(d) = all.find(|d| self::name(d).as_deref() == Some(name)) {
                return Some(d);
            }
        }
    }
    host.default_input_device()
}

/// Recording yields the chunks the stream's thread sends, and stops that
/// thread when Go's loop lets go of it.
struct Recording {
    rx: Receiver<Result<Chunk, Error>>,
    stop: Arc<AtomicBool>,
}

impl Iterator for Recording {
    type Item = Result<Chunk, Error>;

    fn next(&mut self) -> Option<Self::Item> {
        self.rx.recv().ok()
    }
}

impl Drop for Recording {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::Relaxed);
    }
}

fn run(name: &str, tx: &Sender<Result<Chunk, Error>>, stop: &AtomicBool) -> Result<(), Error> {
    let device = device(name).ok_or(Error::Module(MicError::NoDevice))?;
    let config = device.default_input_config().map_err(Error::other)?;
    let rate = config.sample_rate() as i64;
    let channels = config.channels() as usize;
    let stream = match config.sample_format() {
        SampleFormat::F32 => open::<f32>(&device, config.into(), rate, channels, tx),
        SampleFormat::I16 => open::<i16>(&device, config.into(), rate, channels, tx),
        SampleFormat::I32 => open::<i32>(&device, config.into(), rate, channels, tx),
        SampleFormat::U16 => open::<u16>(&device, config.into(), rate, channels, tx),
        SampleFormat::U8 => open::<u8>(&device, config.into(), rate, channels, tx),
        SampleFormat::I8 => open::<i8>(&device, config.into(), rate, channels, tx),
        f => return Err(Error::other(format!("the input device gives samples as {f}"))),
    }?;
    stream.play().map_err(Error::other)?;
    while !stop.load(Ordering::Relaxed) {
        thread::sleep(Duration::from_millis(10));
    }
    Ok(())
}

fn open<T>(
    device: &cpal::Device,
    config: cpal::StreamConfig,
    rate: i64,
    channels: usize,
    tx: &Sender<Result<Chunk, Error>>,
) -> Result<cpal::Stream, Error>
where
    T: SizedSample,
    f32: FromSample<T>,
{
    let data_tx = tx.clone();
    let err_tx = tx.clone();
    device
        .build_input_stream::<T, _, _>(
            config,
            move |data: &[T], _: &_| {
                let samples = data
                    .chunks(channels)
                    .map(|frame| frame.iter().map(|s| f32::from_sample(*s)).sum::<f32>() / channels as f32)
                    .collect();
                let _ = data_tx.send(Ok(Chunk { rate, samples }));
            },
            move |err: cpal::Error| match err.kind() {
                // The stream goes on after these.
                ErrorKind::DeviceChanged | ErrorKind::Xrun | ErrorKind::RealtimeDenied => {}
                _ => {
                    let _ = err_tx.send(Err(Error::other(err)));
                }
            },
            None,
        )
        .map_err(Error::other)
}
