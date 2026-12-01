//! Frame crate docs.

use std::fmt;

/// A CAN frame.
#[derive(Debug, Clone)]
pub struct Frame {
    pub id: u32,
}

pub enum Mode { Fast, Slow }

pub trait Transport {
    fn send(&self, frame: &Frame) -> Result<(), Error>;
    fn name(&self) -> &str { "t" }
}

impl Frame {
    /// Creates a frame.
    pub fn new(id: u32) -> Self {
        let s = r#"}{"#;
        Frame { id }
    }

    fn private(&self) {}
}

impl<T: Into<String>> fmt::Display for Wrapper<T> {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}", 1)
    }
}

pub const MAX_LEN: usize = 8;
static COUNTER: u32 = 0;
pub type Result<T> = std::result::Result<T, Error>;

macro_rules! frame {
    ($id:expr) => { Frame::new($id) };
}

pub async fn run<'a>(x: &'a str) -> &'a str {
    x
}

mod tests {
    #[test]
    fn decodes() {}
}
