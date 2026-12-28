import { ChangeDetectorRef, Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { forkJoin } from 'rxjs';
import { UsageService } from '../../core/services/usage.service';
import { EventItem, SummaryResponse, ToolName } from '../../core/models/usage.models';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css',
})
export class DashboardComponent {
  private readonly usageService = inject(UsageService);
  private readonly cdr = inject(ChangeDetectorRef);

  developerId = 'dev-123';
  month = '2026-12';

  loading = false;
  errorMessage = '';
  emptyState = false;

  summary: SummaryResponse | null = null;
  events: EventItem[] = [];
  readonly tools: ToolName[] = ['copilot', 'cursor', 'devin'];

  search(): void {
    const devId = this.developerId.trim();
    if (!devId) {
      this.errorMessage = 'Informe um developer_id válido.';
      this.cdr.markForCheck();
      return;
    }

    this.loading = true;
    this.errorMessage = '';
    this.emptyState = false;
    this.summary = null;
    this.events = [];
    this.cdr.markForCheck();

    forkJoin({
      summary: this.usageService.getSummary(devId, this.month),
      events: this.usageService.getEvents(devId, 20),
    }).subscribe({
      next: ({ summary, events }) => {
        this.summary = summary;
        this.events = events.items ?? [];
        this.emptyState = this.events.length === 0;
        this.loading = false;
        this.cdr.markForCheck();
      },
      error: (err) => {
        this.loading = false;
        if (err?.status === 404) {
          this.emptyState = true;
        } else {
          this.errorMessage = 'Não foi possível carregar os dados de consumo.';
        }
        this.cdr.markForCheck();
      },
    });
  }
}
