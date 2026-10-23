# Search scope gate

The hybrid search endpoint returns candidates, not answers. Its `status` helps callers avoid showing unrelated passages for clear misses:

- `out_of_scope`: a high-confidence general-help request, such as “How do I build a web application gateway?”, is declined before embedding or database search.
- `no_relevant_material`: the default MiniLM model's nearest semantic candidate is farther than cosine distance `0.75`; the endpoint returns no chunks.
- `needs_evidence_check`: candidates may be relevant, but no answer is established.
- `uncalibrated_model`: a different embedding model is active, so the MiniLM distance cutoff is not applied.

The `0.75` cutoff is deliberately permissive. On the 105-record local corpus, the hard paraphrase “How did you fix a warehouse dashboard that was using too much RAM?” had a nearest relevant distance of `0.679` and remained searchable. Weather (`0.875`), a joke request (`0.875`), and the capital of France (`0.899`) returned no material. These are handpicked diagnostic probes, not a held-out accuracy estimate.

Related but out-of-scope questions can still return candidates: “What are Python decorators?” reached `0.664`, and a stock-price question reached `0.724`. Personal questions with absent facts can look even closer: “What is Travis's favorite movie?” reached `0.449`, and a birth-date question reached `0.172`. Therefore callers must not answer merely because `needs_evidence_check` contains hits. A later answer layer should verify that a cited passage actually supports each claim and abstain otherwise.

Re-evaluate the cutoff with labeled in-scope and off-topic questions after corpus or model changes. Keep uncertain questions in retrieval rather than rejecting them solely because they do not contain the owner's name.
