**Absolutely. In fact, I'd make Apple Intelligence one of the core intelligence engines behind this application.**

There's an interesting opportunity here: rather than requiring an API key, sending repository contents to OpenAI or Anthropic, or running your own local LLM, the macOS app could use Apple's on-device foundation model to analyse documentation as the user works.

This fits the product particularly well because most of the work is relatively small, contextual intelligence:

- Classifying Markdown documents.
- Generating summaries.
- Extracting topics and entities.
- Identifying potential duplicate documents.
- Detecting contradictions.
- Explaining what changed between revisions.
- Identifying documentation that might be stale.
- Suggesting relationships between documents.

You could do a surprising amount of this without sending repository contents anywhere.

## **1. The technology: Apple's Foundation Models framework**

Apple provides a native Swift framework called **Foundation Models**.

It gives developers access to the language model powering Apple Intelligence directly from their applications.

It supports:

- On-device text generation and understanding.
- Summarisation and classification.
- Structured output into Swift data structures.
- Tool calling, allowing the model to interact with your application.
- Streaming generation.
- Image understanding.
- Private Cloud Compute for more demanding workloads, where supported.

It was introduced with macOS 26.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://developer.apple.com\&sz=32)

Apple Developer Documentation+2



The important distinction is that we're not trying to invoke Siri or the Apple Intelligence writing interface. We're embedding the model into our own application using Apple's developer APIs.

Documentation: [Apple Foundation Models developer documentation](https://developer.apple.com/documentation/foundationmodels?utm_source=chatgpt.com).

## **2. What I'd use it for in our application**

I'd create an abstraction called `DocumentationIntelligence`.

The rest of the application doesn't need to know which AI model is being used.

**Documentation Intelligence**

Unified intelligence interface

**Apple Foundation Models**

Local

Fast classification, summaries, extraction and lightweight analysis.

**Advanced AI providers**

Optional

Complex reasoning, repository-wide audits and deeper investigations.

**Local documentation knowledge base**

SQLite · Git · Markdown · Source code · Relationships

I'd use Apple Intelligence as the default, with the ability to configure a more powerful model for jobs that need it.

### **Example: automatically understanding new documents**

Someone creates:

`docs/engine/TRIM_CONTROLLER_INVESTIGATION.md`

The application detects the new file and passes its content to the on-device model.

We ask it to return a structured result:

```
@Generable
struct DocumentAnalysis {
    var title: String
    var summary: String
    var category: String
    var topics: [String]
    var referencedSubsystems: [String]
    var isTemporaryInvestigation: Bool
    var suggestedRelatedDocuments: [String]
}
```

The model returns structured data rather than an arbitrary paragraph.

We save that result against the document's content hash.

If the file changes, its analysis becomes eligible for reprocessing.

This is exactly the sort of task Apple's framework is designed to support.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://developer.apple.com\&sz=32)

Apple Developer Documentation+1



## **3. The really interesting part: give the AI tools**

Apple's framework supports tool calling.

This means the model can request operations from your application rather than simply receiving a big text prompt.

We could expose tools such as:

| Tool                     | What it does                          |
| ------------------------ | ------------------------------------- |
| `search_documents`       | Search the local documentation index  |
| `get_document`           | Retrieve a Markdown document          |
| `get_git_history`        | Inspect its revision history          |
| `find_code_references`   | Find related source files and symbols |
| `find_related_documents` | Retrieve related documentation        |
| `get_document_changes`   | Examine changes since verification    |
| `find_broken_references` | Retrieve known integrity problems     |

Imagine asking the application:

> Is our engine trim documentation still accurate?

The model could:

1. Find the relevant documentation.
2. Identify referenced source files.
3. Retrieve their latest changes.
4. Examine related documentation.
5. Compare the documented behaviour against the available implementation evidence.
6. Return a structured audit report.

The model decides which tools to call, while your application controls what those tools are allowed to do.

Apple explicitly supports this architecture.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://developer.apple.com\&sz=32)

Apple Developer Documentation+1



## **4. What should run locally versus using a more powerful model?**

I'd make this distinction very deliberate.

| Application task                                      | Apple on-device model    |
| ----------------------------------------------------- | ------------------------ |
| Document classification                               | Excellent fit            |
| Title and summary generation                          | Excellent fit            |
| Topic extraction                                      | Excellent fit            |
| Document tagging                                      | Excellent fit            |
| Document relationship suggestions                     | Good fit                 |
| Section-level change summaries                        | Good fit                 |
| Identifying potential duplication                     | Good fit                 |
| Finding contradictions across many documents          | Better with larger model |
| Auditing complex implementation against documentation | Better with larger model |
| Understanding entire repository architecture          | Larger model recommended |

One important limitation: Apple's on-device model has a relatively small context window compared with larger hosted models. Apple's documentation describes a 4,096-token context limit for the on-device model, with APIs to inspect context capacity and token usage. You need to chunk documents and retrieve relevant context rather than feed it an entire repository.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://developer.apple.com\&sz=32)

Apple Developer Documentation+2



Also, don't use an LLM to determine whether a file exists, whether a Git commit changed something, or whether a Markdown link is broken. Those are deterministic operations.

Use AI for interpretation.

## **5. A feature I'd particularly like: continuous documentation intelligence**

Imagine the app sitting in the background while developers work.

**Background intelligence**

Enabled

Illustrative activity feed

1. **New document detected**

   `ENGINE_TRIM.md`

   Apple model classified it as an architecture investigation.
2. **Related documents discovered**

   Found 4 documents covering engine trim control.
3. **Potential duplication**

   68% content overlap with `TRIM_ARCHITECTURE.md`.

   Review suggested
4. **Source code changed**

   `trim_controller.cpp` changed. Two documents reference affected symbols.

   Freshness review required

This could happen automatically, with AI work queued intelligently so it doesn't consume resources every time a file changes.

I'd also make analysis results reproducible: record the document hash, model identifier, prompt version, timestamp and supporting evidence. That way, we know exactly what was analysed and when.

## **6. A practical Swift implementation**

The basic integration is surprisingly small.

```
import FoundationModels

@Generable
struct DocumentSummary {
    var summary: String
    var category: String
    var tags: [String]
}

@available(macOS 26.0, *)
func analyseDocument(_ markdown: String) async throws
    -> DocumentSummary {

    let model = SystemLanguageModel.default

    guard case .available = model.availability else {
        throw DocumentationError.modelUnavailable
    }

    let session = LanguageModelSession(
        instructions: """
        You are a documentation analyst.
        Analyse Markdown documentation.
        Classify its purpose and identify its topics.
        Do not invent information.
        """
    )

    let result = try await session.respond(
        to: """
        Analyse this document:

        \(markdown)
        """,
        generating: DocumentSummary.self
    )

    return result.content
}
```

This is a simplified starting point; production code should also handle context limits, unsupported languages, cancellation and model availability.

Apple's developer documentation has the complete implementation guidance: [Generating content with Foundation Models](https://developer.apple.com/documentation/FoundationModels/generating-content-and-performing-tasks-with-foundation-models?utm_source=chatgpt.com).

# **7. My proposed product decision**

I'd actually introduce an entire subsystem into the application:

**Documentation Intelligence Engine**

A first-class application subsystem

**Automatic intelligence**

- Classification
- Summarisation
- Topic extraction
- Relationship discovery
- Duplicate detection
- Documentation change analysis

**On-demand intelligence**

- Audit this document
- Explain this subsystem
- Find conflicting documentation
- Explain what has become stale
- Suggest documentation improvements

**Agent integration**

- MCP tools
- Agent-readable documentation index
- Documentation verification
- Change registration
- Suggested updates

  Default intelligence provider

  **Apple Foundation Models**

One final consideration: make Apple Intelligence an optional capability, not a hard requirement. Check `SystemLanguageModel.default.availability` at runtime and gracefully support Macs that don't have compatible hardware or Apple Intelligence enabled.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://developer.apple.com\&sz=32)

Apple Developer Documentation+1



**My vote:** build the application in SwiftUI, use SQLite as its knowledge store, FSEvents and Git for deterministic observation, and Foundation Models for background intelligence.

That gives us a genuinely native macOS application with useful AI capabilities, no mandatory subscriptions, no API keys and no requirement to upload someone's private source code.

It is a very compelling combination for this particular product.