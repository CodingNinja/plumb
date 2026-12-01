//! Trim helpers.

use std::collections::HashMap;

/// The largest trim.
pub const MAX_TRIM: u32 = 64;

static COUNTER: u32 = 0;

/// A trim engine.
#[derive(Debug, Clone)]
pub struct Engine {
    /// The current level.
    pub level: u32,
    cache: HashMap<String, u32>,
}

/// Trim modes.
pub enum Mode {
    Fast,
    Slow,
}

/// Anything that trims.
pub trait Trimmer {
    /// Applies a trim.
    fn apply(&self, amount: u32) -> u32;
}

impl Engine {
    /// Makes an engine.
    pub fn new(level: u32) -> Self {
        Engine { level, cache: HashMap::new() }
    }

    fn reset(&mut self) {
        self.level = 0;
    }
}

impl Trimmer for Engine {
    fn apply(&self, amount: u32) -> u32 {
        self.level + amount
    }
}

pub type Level = u32;

/// Squares a number.
macro_rules! square {
    ($x:expr) => {
        $x * $x
    };
}

mod inner {
    pub fn helper() {}
}

// Not a doc comment.
fn private_helper() {}
