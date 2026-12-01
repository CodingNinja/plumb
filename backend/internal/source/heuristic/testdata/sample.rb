# frozen_string_literal: true

# A frame decoder.
# Decodes bytes.
class Decoder < Base
  MAX = 8

  # Decodes bytes.
  def decode(bytes, strict: false)
    s = "a #{bytes.map { |b| b }} }"
    if bytes.size > 4
      return nil
    end
    bytes.each do |b|
      puts b
    end
    text = <<~EOS
      } def not_a_method
    EOS
  end

  def self.create
    new
  end

  def size = 4

  class << self
    def build; end
  end

  private

  def secret; 1; end
end

module Util
  def helper(x)
    x
  end
end

def top_level
  1
end
