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
  readonly tools: ToolName[] = ['bedrock', 'copilot', 'devin'];

  search(): void {
    const devId = this.developerId.trim();
    if (!devId) {
      this.errorMessage = 'Informe um developer_id válido.';
      this.cdr.markForCheck();
      return;
    }

    const selectedMonth = this.month?.trim() || '';
    this.loading = true;
    this.errorMessage = '';
    this.emptyState = false;

    forkJoin({
      summary: this.usageService.getSummary(devId, selectedMonth || undefined),
      events: this.usageService.getEvents(devId, 20),
    }).subscribe({
      next: ({ summary, events }) => {
        const effectiveMonth = selectedMonth || summary?.month || '';
        const rawItems = events.items ?? [];
        const filteredEvents = effectiveMonth
          ? rawItems.filter((item) => item.timestamp?.startsWith(effectiveMonth))
          : rawItems;

        this.summary = summary;
        this.events = filteredEvents;
        this.emptyState =
          (summary?.total_events ?? 0) === 0 && filteredEvents.length === 0;
        this.loading = false;
        this.cdr.markForCheck();
      },
      error: () => {
        this.summary = null;
        this.events = [];
        this.emptyState = true;
        this.errorMessage = 'Não foi possível carregar os dados de uso.';
        this.loading = false;
        this.cdr.markForCheck();
      },
    });
  }
}

