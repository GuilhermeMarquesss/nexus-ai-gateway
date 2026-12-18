# 0001 — Repositório independente

O Nexus AI Gateway terá contratos de chat, adaptadores de modelos e políticas de consumo com ciclos de versão próprios. Uma branch permanente dificultaria a manutenção independente dos dois produtos.

O projeto começa com um módulo Go próprio. O Nexus Gateway permanece independente. Qualquer extração de código compartilhado deverá preservar os contratos e os testes de ambos os projetos.
