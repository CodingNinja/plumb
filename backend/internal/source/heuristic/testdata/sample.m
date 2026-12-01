#import <Foundation/Foundation.h>

#define MAX_FRAMES 8

/** A decoder. */
@interface Decoder : NSObject {
    int _depth;
}
- (instancetype)initWithDepth:(int)depth;
+ (Decoder *)shared;
@end

@implementation Decoder

- (instancetype)initWithDepth:(int)depth {
    if (self = [super init]) { _depth = depth; }
    return self;
}

+ (Decoder *)shared {
    return nil;
}

@end

static int helper(int x) {
    return x + 1;
}
