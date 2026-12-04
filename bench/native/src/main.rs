//! Native anydoc for the benchmark and the parity test in `bench/`.
//!
//! - `bench <samples> <millis> <file>...` prints, for each file, its name and
//!   the median time of a Markdown conversion in nanoseconds, tab-separated.
//!   Each sample converts repeatedly for `millis` milliseconds and keeps the
//!   mean, as Go's `testing.B` does. Set `RAYON_NUM_THREADS=1` to convert on
//!   a single thread.
//! - `report <file>` prints the detected format, the Markdown, and the
//!   document model in the form `bench/parity_test.go` writes for the Go
//!   library, so the two compare byte for byte.
//! - `extensions <extension>...` prints the format each extension names.

mod report;

use std::path::Path;
use std::process::ExitCode;
use std::time::{Duration, Instant};

use anydoc::Format;

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();

    match args.split_first() {
        Some((command, rest)) if command == "bench" && rest.len() >= 2 => {
            let samples = rest[0].parse().expect("samples is a number");
            let millis = rest[1].parse().expect("millis is a number");

            for path in &rest[2..] {
                let median = bench(path, samples, Duration::from_millis(millis));
                println!("{}\t{}", name(path), median.as_nanos());
            }

            ExitCode::SUCCESS
        }
        Some((command, [path])) if command == "report" => {
            let data = std::fs::read(path).expect("read the fixture");
            print!(
                "{}",
                report::report(&data, Format::from_path(Path::new(path)))
            );

            ExitCode::SUCCESS
        }
        Some((command, extensions)) if command == "extensions" => {
            for extension in extensions {
                println!(
                    "{extension}\t{}",
                    report::format(Format::from_extension(extension))
                );
            }

            ExitCode::SUCCESS
        }
        _ => {
            eprintln!(
                "usage: anydoc-native bench <samples> <millis> <file>... | report <file> | extensions <extension>..."
            );

            ExitCode::from(2)
        }
    }
}

/// Converts the file to Markdown with the format its extension names, as the
/// Go benchmark does, and returns the median of the samples' mean times.
fn bench(path: &str, samples: usize, duration: Duration) -> Duration {
    let data = std::fs::read(path).expect("read the fixture");
    let format = Format::from_path(Path::new(path));

    let mut means: Vec<Duration> = (0..samples)
        .map(|_| {
            let start = Instant::now();
            let mut runs = 0;

            while runs == 0 || start.elapsed() < duration {
                let _ = std::hint::black_box(anydoc::to_markdown_bytes(
                    std::hint::black_box(&data),
                    format,
                ));
                runs += 1;
            }

            start.elapsed() / runs
        })
        .collect();

    means.sort();
    means[means.len() / 2]
}

fn name(path: &str) -> &str {
    Path::new(path)
        .file_name()
        .and_then(|name| name.to_str())
        .unwrap_or(path)
}
