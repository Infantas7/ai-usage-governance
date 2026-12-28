import { TestBed } from '@angular/core/testing';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideHttpClient } from '@angular/common/http';
import { UsageService } from './usage.service';

describe('UsageService', () => {
  let service: UsageService;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(UsageService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('deve consultar o resumo mensal com o parâmetro month', () => {
    service.getSummary('dev-123', '2026-12').subscribe((res) => {
      expect(res.total_events).toBe(57);
    });

    const req = httpMock.expectOne(
      'http://localhost:8080/developers/dev-123/summary?month=2026-12'
    );
    expect(req.request.method).toBe('GET');
    req.flush({
      developer_id: 'dev-123',
      month: '2026-12',
      total_cost_usd: 182.4,
      total_events: 57,
      by_tool: {},
      last_activity: '2026-12-15T10:30:00Z',
    });
  });
});
