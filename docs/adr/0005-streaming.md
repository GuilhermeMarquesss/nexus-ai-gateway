# 0005 — Streaming SSE e contagens por resposta

O contrato de provedor da fase 2 ganha uma operação incremental. O adaptador interpreta [NDJSON do Ollama](https://docs.ollama.com/api/streaming) ou SSE compatível e entrega texto ao handler por uma função síncrona. Cada escrita é descarregada imediatamente. Um cliente lento limita a leitura do provedor. Não há fila ilimitada nem remontagem da resposta completa.

O prazo de inferência inclui o fluxo. Cada escrita tem limite de dez segundos, respeitando o prazo restante. A leitura é limitada a 4 MiB por fluxo e 256 KiB por linha ou evento. O primeiro conteúdo válido inicia a resposta HTTP. Após esse ponto, um erro não pode alterar o status já enviado. A ausência de [DONE] sinaliza interrupção. Nenhum POST é repetido.

O gateway usa [prompt_eval_count e eval_count](https://docs.ollama.com/api/chat) no protocolo nativo e usage no compatível. O total é a soma dos dois contadores. Valores parciais ou inconsistentes não são apresentados como consumo real. A ausência de uma contagem é diferente de zero. Não há estimador local, persistência ou cobrança nesta etapa.

O modo incremental segue a opção [stream_options.include_usage](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create). O último evento JSON contém as contagens quando solicitadas e disponíveis. Uma desconexão pode impedir seu recebimento. Os eventos e o texto não são registrados nos logs.
